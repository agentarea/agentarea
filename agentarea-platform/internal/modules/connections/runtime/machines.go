package runtime

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/gateway"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/store"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/workload"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/service"
	dataplanesapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
)

// Machines are the workspaces' own machines (ADR-0075). A connection that
// names one runs its workload there and nowhere else (ADR-0077); the workload
// is neither metered nor billed, so no spec hook, lifecycle participant or
// operation observer sees it.
type Machines struct {
	Placement dataplanesapi.Machines
	// Backend reaches machineID's host API through its socket.
	Backend func(machineID string) (MachineBackend, error)
}

// MachineBackend is one machine's host API.
type MachineBackend interface {
	workload.Backend
	Remote
	// Instances lists the workloads the machine runs for the control plane.
	Instances(ctx context.Context) ([]string, error)
}

// ReasonDataplaneLost is a workload released because its machine went away.
const ReasonDataplaneLost = "dataplane_lost"

// ReasonPlacementChanged is a workload stopped because its connection now
// runs elsewhere.
const ReasonPlacementChanged = "placement_changed"

// ReasonFilesReplaced is a workload stopped because the files it keeps
// between runs were replaced.
const ReasonFilesReplaced = "files_replaced"

// ReasonMachineFull is a workload released from a machine that runs as many as
// it may, to start on another.
const ReasonMachineFull = "machine_full"

const noDataplaneRetry = 5 * time.Second

// NoDataplaneError is a connection whose machine cannot take its workload:
// not connected, reconnecting, revoked or not its workspace's, none of its
// workspace's machines fits it, or a deployment without data planes. The
// workload never falls back to the platform or moves to another machine.
type NoDataplaneError struct {
	WorkspaceID string
	MachineID   string
	// Why: no machine of the workspace can take a connection that runs on
	// any of them, and why.
	Why string
	// Off: the deployment has no data planes.
	Off bool
	// Reconnecting: the workload's machine lost its socket within the grace;
	// the workload stays bound to it.
	Reconnecting bool
	// Full: only room is missing; a workload that stops makes it.
	Full bool
	// NotConnected: the machine holds no socket now; else it is revoked,
	// gone or not the workspace's.
	NotConnected bool
}

func (e *NoDataplaneError) Error() string {
	switch {
	case e.Reconnecting:
		return "the data plane running this MCP server is reconnecting"
	case e.Off:
		return "this MCP server runs on a machine of its workspace, and machines are not enabled on this deployment"
	case e.Why != "":
		return e.Why
	case e.NotConnected:
		return "the machine this MCP server runs on is not connected"
	}
	return "the machine this MCP server runs on is revoked, not this workspace's, or runs no MCP servers; choose another for it, or none to run it on AgentArea"
}

// FailureReason is what the caller is told.
func (e *NoDataplaneError) FailureReason() string { return e.Error() }

// NoCapacity is a refusal that ends by itself soon: another workload stops,
// or the machine reconnects.
func (e *NoDataplaneError) NoCapacity() bool { return e.Full || e.Reconnecting }

// RetryDelay is when a machine may have connected.
func (e *NoDataplaneError) RetryDelay() time.Duration { return noDataplaneRetry }

// at is where an instance's workload runs when that is not the platform.
type at struct {
	machine string
	backend MachineBackend
}

func (r *Runtime) backendOf(inst *instance) workload.Backend {
	if inst.at != nil {
		return inst.at.backend
	}
	return r.d.Backend
}

func (r *Runtime) remoteOf(inst *instance) Remote {
	if inst.at != nil {
		return inst.at.backend
	}
	return r.d.Remote
}

func onMachine(inst *instance) bool { return inst.at != nil }

// live states hold a workload; the binding to a machine lasts as long.
func live(state string) bool {
	switch state {
	case "ready", "starting", "reaping":
		return true
	}
	return false
}

func (r *Runtime) reach(inst *instance, machineID string) error {
	b, err := r.d.Machines.Backend(machineID)
	if err != nil {
		return fmt.Errorf("reach data plane %s: %w", machineID, err)
	}
	inst.DataplaneID, inst.at = machineID, &at{machine: machineID, backend: b}
	return nil
}

// Where a connection runs (ADR-0077).
const (
	runOnPlatform = "platform"
	runOnMachine  = "machine"
	runOnMachines = "machines"
)

// place decides, under the instance's lock and before it starts, where its
// workload runs: where it runs now while that is where its connection says;
// else on the machine its connection names, on the one of its workspace's
// machines placement picks, or on the platform (ADR-0077). A workload never
// falls back to the platform, and one that names a machine never moves to
// another.
func (r *Runtime) place(ctx context.Context, inst *instance) error {
	// The instance was loaded before its lock: read where it is bound now.
	row, err := r.loadRow(ctx, inst.ID)
	if err != nil {
		return err
	}
	inst.DataplaneID, inst.State, inst.at, inst.anyMachine = "", row.LifecycleState, nil, row.RunOn == runOnMachines
	if row.DataplaneID.Valid {
		inst.DataplaneID = row.DataplaneID.UUID.String()
	}
	machine := ""
	if row.MachineID.Valid {
		machine = row.MachineID.UUID.String()
	}
	if r.d.Machines == nil {
		if row.RunOn != runOnPlatform {
			return &NoDataplaneError{WorkspaceID: inst.WorkspaceID, MachineID: machine, Off: true}
		}
		return nil
	}
	if live(inst.State) && !stays(row.RunOn, inst.DataplaneID, machine) {
		if err := r.moveOff(ctx, inst); err != nil {
			return err
		}
	}
	if inst.DataplaneID != "" {
		if live(inst.State) {
			err := r.d.Machines.Placement.Usable(ctx, inst.WorkspaceID, inst.DataplaneID)
			if err == nil {
				return r.reach(inst, inst.DataplaneID)
			}
			if errors.Is(err, dataplanesapi.ErrReconnecting) {
				return &NoDataplaneError{WorkspaceID: inst.WorkspaceID, MachineID: inst.DataplaneID, Reconnecting: true}
			}
			if !errors.Is(err, dataplanesapi.ErrUnavailable) {
				return fmt.Errorf("check data plane %s: %w", inst.DataplaneID, err)
			}
			r.d.Log.WarnContext(ctx, "an MCP workload's data plane is gone; releasing it", "instance_id", inst.ID,
				"dataplane_id", inst.DataplaneID, "reason", err.Error())
			if err := r.release(ctx, inst.ID); err != nil {
				return err
			}
		} else if err := r.leave(ctx, inst); err != nil {
			return err
		}
		inst.DataplaneID, inst.State = "", "dormant"
	}
	if live(inst.State) {
		return nil
	}
	switch row.RunOn {
	case runOnMachine:
		if err := r.d.Machines.Placement.Usable(ctx, inst.WorkspaceID, machine); err != nil {
			return r.unusable(inst, machine, err)
		}
		if err := r.bindNamed(ctx, inst, machine); err != nil {
			return err
		}
	case runOnMachines:
		cands, err := r.d.Machines.Placement.Candidates(ctx, inst.WorkspaceID)
		if err != nil {
			return r.noMachine(inst, err)
		}
		cands = slices.DeleteFunc(cands, func(c dataplanesapi.Candidate) bool { return slices.Contains(inst.full, c.ID) })
		if machine, err = r.pick(ctx, inst, cands); err != nil {
			if none, ok := errors.AsType[*NoDataplaneError](err); ok && len(inst.full) > 0 {
				return &NoDataplaneError{WorkspaceID: none.WorkspaceID, Full: true,
					Why: "the workspace's machines with the memory for this MCP server already run as many servers as they may"}
			}
			return err
		}
	default:
		return nil
	}
	r.d.Log.InfoContext(ctx, "MCP workload placed on its connection's data plane", "instance_id", inst.ID, "dataplane_id", machine)
	return r.reach(inst, machine)
}

// stays is whether a live workload bound to machine bound ("": the
// platform) runs where its connection says: run on runOn, naming machine.
func stays(runOn, bound, named string) bool {
	switch runOn {
	case runOnMachine:
		return bound == named
	case runOnMachines:
		return bound != ""
	}
	return bound == ""
}

// moveOff stops a live workload that runs where its connection no longer
// says. The connection's service stops it before it changes the placement;
// this stops one an admission started in between. One with a live lease
// keeps serving until its leases end, and the first admission after them
// moves it.
func (r *Runtime) moveOff(ctx context.Context, inst *instance) error {
	id, err := parseID(inst.ID)
	if err != nil {
		return err
	}
	var active bool
	if err := r.readQ(ctx, func(s *store.Queries) error {
		active, err = s.LiveLeaseExists(ctx, id)
		return err
	}); err != nil {
		return err
	}
	if active {
		r.d.Log.InfoContext(ctx, "an MCP workload runs where its connection no longer says; it moves once its calls end",
			"instance_id", inst.ID, "dataplane_id", inst.DataplaneID)
		return nil
	}
	if err := r.resolveForRemoval(ctx, inst); err != nil {
		return err
	}
	r.d.Log.InfoContext(ctx, "stopping an MCP workload that runs where its connection no longer says", "instance_id", inst.ID,
		"dataplane_id", inst.DataplaneID)
	if err := r.retireNow(ctx, id, inst, ReasonPlacementChanged); err != nil {
		return err
	}
	inst.DataplaneID, inst.State, inst.at, inst.unreachable = "", "dormant", nil, false
	return nil
}

// bindNamed binds a workload to the machine its connection names when it has
// the memory for it. One that reports no memory (not a Linux host, or an
// older agent) is taken at its owner's word.
func (r *Runtime) bindNamed(ctx context.Context, inst *instance, machine string) error {
	cands, err := r.d.Machines.Placement.Candidates(ctx, inst.WorkspaceID)
	if err != nil && !errors.Is(err, dataplanesapi.ErrNoMachine) {
		return fmt.Errorf("read the memory of data plane %s: %w", machine, err)
	}
	for _, c := range cands {
		if c.ID == machine {
			_, err := r.pick(ctx, inst, []dataplanesapi.Candidate{c})
			return err
		}
	}
	need, err := memoryLimit(inst.Spec)
	if err != nil {
		return err
	}
	return r.bind(ctx, inst.ID, machine, need)
}

// pickAttempts bounds placing again when starts at the same moment took the
// memory of the machine picked first.
const pickAttempts = 3

// pick binds a workload that runs on any of its workspace's machines to the
// one with the most free memory that covers its limit (ADR-0077). Free
// memory counts what the control plane committed to the machine's
// workloads, which its last report may not show yet. Starts at the same
// moment may each fit alone: each checks after it binds that the machine's
// commitments stay within its memory, and one that finds them over unbinds
// and picks again.
func (r *Runtime) pick(ctx context.Context, inst *instance, cands []dataplanesapi.Candidate) (string, error) {
	limit, err := memoryLimit(inst.Spec)
	if err != nil {
		return "", err
	}
	for range pickAttempts {
		committed, err := r.committed(ctx, cands)
		if err != nil {
			return "", err
		}
		c, need, err := dataplanesapi.Fittest(cands, limit, committed)
		if err != nil {
			return "", r.noMachine(inst, err)
		}
		if err := r.bind(ctx, inst.ID, c.ID, need); err != nil {
			return "", err
		}
		after, err := r.committed(ctx, []dataplanesapi.Candidate{c})
		if err != nil {
			return "", err
		}
		if after[c.ID] <= c.Capacity.MemoryTotalBytes {
			return c.ID, nil
		}
		r.d.Log.InfoContext(ctx, "starts at the same moment took a data plane's memory; placing again", "instance_id", inst.ID, "dataplane_id", c.ID)
		if err := r.unbind(ctx, inst.ID); err != nil {
			return "", err
		}
	}
	return "", &NoDataplaneError{WorkspaceID: inst.WorkspaceID, Full: true,
		Why: "other MCP servers starting now took the free memory of the workspace's machines; try again"}
}

func (r *Runtime) noMachine(inst *instance, err error) error {
	if errors.Is(err, dataplanesapi.ErrNoMachine) {
		return &NoDataplaneError{WorkspaceID: inst.WorkspaceID, Why: err.Error(), Full: errors.Is(err, dataplanesapi.ErrNoRoom)}
	}
	return fmt.Errorf("pick a data plane: %w", err)
}

// committed is the memory the control plane committed to each candidate's
// workloads: what each was bound with, or the machine's default limit.
func (r *Runtime) committed(ctx context.Context, cands []dataplanesapi.Candidate) (map[string]int64, error) {
	ids := make([]uuid.UUID, 0, len(cands))
	defaults := make(map[string]int64, len(cands))
	for _, c := range cands {
		u, err := uuid.Parse(c.ID)
		if err != nil {
			return nil, fmt.Errorf("data plane id %q: %w", c.ID, err)
		}
		ids = append(ids, u)
		defaults[c.ID] = c.Capacity.DefaultMemoryBytes
	}
	out := make(map[string]int64, len(cands))
	err := r.readQ(ctx, func(s *store.Queries) error {
		rows, err := s.Committed(ctx, ids)
		for _, row := range rows {
			id := row.DataplaneID.UUID.String()
			out[id] = row.Bytes + row.Unsized*defaults[id]
		}
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("read the memory committed to data planes: %w", err)
	}
	return out, nil
}

// memoryLimit is the memory limit an instance's spec sets, in bytes; 0 when
// it sets none. It reads the Docker syntax (a b/k/m/g suffix, binary) and the
// Kubernetes binary one (Ki/Mi/Gi), a fraction included.
func memoryLimit(js map[string]any) (int64, error) {
	var spec workload.Spec
	applyResourceLimits(&spec, js)
	raw := strings.TrimSpace(spec.Resources.Limits.Memory)
	if raw == "" {
		return 0, nil
	}
	refused := &SpecRefusedError{Reason: fmt.Sprintf("memory limit %q is not a byte count", raw)}
	value := strings.TrimSuffix(strings.ToLower(raw), "i")
	if value == "" {
		return 0, refused
	}
	shift := 0
	switch value[len(value)-1] {
	case 'b':
		value = value[:len(value)-1]
	case 'k':
		value, shift = value[:len(value)-1], 10
	case 'm':
		value, shift = value[:len(value)-1], 20
	case 'g':
		value, shift = value[:len(value)-1], 30
	}
	n, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	bytes := n * float64(int64(1)<<shift)
	if err != nil || math.IsNaN(bytes) || bytes < 1 || bytes > math.MaxInt64/2 {
		return 0, refused
	}
	return int64(math.Ceil(bytes)), nil
}

// unusable is the refusal of a machine the workspace may not send a
// workload now, or the error that kept that from being decided.
func (r *Runtime) unusable(inst *instance, machine string, err error) error {
	switch {
	case errors.Is(err, dataplanesapi.ErrReconnecting):
		return &NoDataplaneError{WorkspaceID: inst.WorkspaceID, MachineID: machine, Reconnecting: true}
	case errors.Is(err, dataplanesapi.ErrNotConnected):
		return &NoDataplaneError{WorkspaceID: inst.WorkspaceID, MachineID: machine, NotConnected: true}
	case errors.Is(err, dataplanesapi.ErrUnavailable):
		return &NoDataplaneError{WorkspaceID: inst.WorkspaceID, MachineID: machine}
	}
	return fmt.Errorf("check data plane %s: %w", machine, err)
}

// leave unbinds an instance whose workload ended, removing the workload from
// its machine first; a machine that cannot be reached removes it when it
// connects again (Connected).
func (r *Runtime) leave(ctx context.Context, inst *instance) error {
	err := r.d.Machines.Placement.Usable(ctx, inst.WorkspaceID, inst.DataplaneID)
	switch {
	case err == nil:
		b, err := r.d.Machines.Backend(inst.DataplaneID)
		if err != nil {
			return fmt.Errorf("reach data plane %s: %w", inst.DataplaneID, err)
		}
		if err := r.saveState(ctx, b, inst.DataplaneID, inst.WorkspaceID, inst.ID); err != nil {
			return err
		}
		err = b.Delete(ctx, inst.ID)
		if err != nil && !errors.Is(err, workload.ErrNotFound) && !errors.Is(err, dataplanesapi.ErrUnavailable) {
			return fmt.Errorf("remove MCP workload %s from data plane %s: %w", inst.ID, inst.DataplaneID, err)
		}
	case !errors.Is(err, dataplanesapi.ErrUnavailable):
		return fmt.Errorf("check data plane %s: %w", inst.DataplaneID, err)
	}
	return r.unbind(ctx, inst.ID)
}

// resolve finds where a loaded instance's workload runs now, without placing
// it: false when it is bound to a machine that cannot be reached.
func (r *Runtime) resolve(ctx context.Context, inst *instance) (bool, error) {
	if r.d.Machines == nil || inst.DataplaneID == "" {
		return true, nil
	}
	err := r.d.Machines.Placement.Usable(ctx, inst.WorkspaceID, inst.DataplaneID)
	if errors.Is(err, dataplanesapi.ErrUnavailable) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, r.reach(inst, inst.DataplaneID)
}

// bind binds an instance to machineID with the memory placement committed
// to it there; 0: the machine's default limit.
func (r *Runtime) bind(ctx context.Context, instanceID, machineID string, memoryBytes int64) error {
	id, err := parseID(instanceID)
	if err != nil {
		return err
	}
	m, err := uuid.Parse(machineID)
	if err != nil {
		return fmt.Errorf("data plane id %q: %w", machineID, err)
	}
	return r.d.DB.Global().Write(ctx, func(ctx context.Context, q db.Querier) error {
		n, err := store.New(q).BindDataplane(ctx, store.BindDataplaneParams{InstanceID: id, DataplaneID: uuid.NullUUID{UUID: m, Valid: true},
			MemoryBytes: memoryBytes})
		if err == nil && n == 0 {
			return gateway.ErrInstanceNotFound
		}
		return err
	})
}

func (r *Runtime) unbind(ctx context.Context, instanceID string) error {
	id, err := parseID(instanceID)
	if err != nil {
		return err
	}
	return r.d.DB.Global().Write(ctx, func(ctx context.Context, q db.Querier) error {
		return store.New(q).UnbindDataplane(ctx, id)
	})
}

// release marks a workload on a lost machine dormant, which unbinds it; the
// machine removes the workload when it connects again (Connected).
func (r *Runtime) release(ctx context.Context, instanceID string) error {
	id, err := parseID(instanceID)
	if err != nil {
		return err
	}
	return r.setState(ctx, id, "dormant", TransitionRetired, ReasonDataplaneLost, "")
}

// Lost releases every workload bound to a machine whose socket ended with no
// process holding it: the next call places each again.
func (r *Runtime) Lost(ctx context.Context, machineID string) error {
	ids, err := r.boundTo(ctx, machineID)
	if err != nil {
		return err
	}
	var errs []error
	for _, id := range ids {
		err := r.releaseLost(ctx, id, machineID)
		if err != nil {
			errs = append(errs, fmt.Errorf("release MCP instance %s: %w", id, err))
		}
	}
	return errors.Join(errs...)
}

// lostInstanceTimeout bounds releasing one instance of a lost machine, so one
// stuck instance holds up none of the others.
const lostInstanceTimeout = 30 * time.Second

func (r *Runtime) releaseLost(ctx context.Context, id, machineID string) error {
	ctx, cancel := context.WithTimeout(ctx, lostInstanceTimeout)
	defer cancel()
	return r.withInstanceLock(ctx, id, func(ctx context.Context) error {
		row, err := r.loadRow(ctx, id)
		if err != nil {
			return err
		}
		if !row.DataplaneID.Valid || row.DataplaneID.UUID.String() != machineID {
			return nil
		}
		if err := r.d.Machines.Placement.Usable(ctx, row.WorkspaceID, machineID); err == nil {
			return nil
		} else if !errors.Is(err, dataplanesapi.ErrUnavailable) {
			return err
		}
		return r.release(ctx, id)
	})
}

// maxReportedWorkloads is the most workloads a connecting machine may
// report: a larger list is not acted on.
const maxReportedWorkloads = 1000

// Connected removes, from a machine of workspaceID that just connected,
// every workload the control plane no longer binds to it: those it ran while
// it was away. Only a workload of the machine's workspace is checked under
// its lock; any other the machine has no business running is removed as is.
func (r *Runtime) Connected(ctx context.Context, workspaceID, machineID string) error {
	b, err := r.d.Machines.Backend(machineID)
	if err != nil {
		return err
	}
	running, err := b.Instances(ctx)
	if err != nil {
		return fmt.Errorf("list the workloads of data plane %s: %w", machineID, err)
	}
	if len(running) > maxReportedWorkloads {
		return fmt.Errorf("data plane %s reports %d workloads, more than %d: not cleaned", machineID, len(running), maxReportedWorkloads)
	}
	bound, err := r.boundTo(ctx, machineID)
	if err != nil {
		return err
	}
	keep := make(map[string]bool, len(bound))
	for _, id := range bound {
		keep[id] = true
	}
	var ids []uuid.UUID
	for _, id := range running {
		if u, err := uuid.Parse(id); err == nil && !keep[id] {
			ids = append(ids, u)
		}
	}
	own := map[string]bool{}
	if err := r.readQ(ctx, func(s *store.Queries) error {
		found, err := s.InstancesOfWorkspace(ctx, store.InstancesOfWorkspaceParams{Ids: ids, WorkspaceID: workspaceID})
		for _, id := range found {
			own[id.String()] = true
		}
		return err
	}); err != nil {
		return fmt.Errorf("read the workloads of data plane %s: %w", machineID, err)
	}
	var errs []error
	for _, id := range running {
		if keep[id] {
			continue
		}
		remove := r.removeFrom(b, machineID, id)
		if own[id] {
			err = r.removeUnbound(ctx, machineID, id, func(ctx context.Context) error {
				// It ran while the machine was away; nothing ran since if its files are still the kept ones.
				if err := r.saveState(ctx, b, machineID, workspaceID, id); err != nil {
					return err
				}
				return remove(ctx)
			})
		} else {
			err = remove(ctx)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("remove MCP workload %s from data plane %s: %w", id, machineID, err))
		}
	}
	return errors.Join(errs...)
}

func (r *Runtime) removeFrom(b MachineBackend, machineID, id string) func(context.Context) error {
	return func(ctx context.Context) error {
		r.d.Log.InfoContext(ctx, "removing an MCP workload its data plane runs unbound", "instance_id", id, "dataplane_id", machineID)
		if err := b.Delete(ctx, id); err != nil && !errors.Is(err, workload.ErrNotFound) {
			return err
		}
		return nil
	}
}

// removeUnbound removes a workload of the machine's workspace unless, under
// its lock, the instance is bound to that machine again.
func (r *Runtime) removeUnbound(ctx context.Context, machineID, id string, remove func(context.Context) error) error {
	return r.withInstanceLock(ctx, id, func(ctx context.Context) error {
		row, err := r.loadRow(ctx, id)
		if err != nil && !errors.Is(err, gateway.ErrInstanceNotFound) {
			return err
		}
		if err == nil && row.DataplaneID.Valid && row.DataplaneID.UUID.String() == machineID {
			return nil
		}
		return remove(ctx)
	})
}

func (r *Runtime) boundTo(ctx context.Context, machineID string) ([]string, error) {
	m, err := uuid.Parse(machineID)
	if err != nil {
		return nil, fmt.Errorf("data plane id %q: %w", machineID, err)
	}
	var out []string
	err = r.readQ(ctx, func(s *store.Queries) error {
		ids, err := s.BoundTo(ctx, uuid.NullUUID{UUID: m, Valid: true})
		for _, id := range ids {
			out = append(out, id.String())
		}
		return err
	})
	return out, err
}

// refuseImportOnMachines: an npx/uvx server whose connection runs on its
// workspace's machines runs there as a command on the mcp-base image. Import builds an
// image on the platform's side, which a machine may not be able to pull.
func (r *Runtime) refuseImportOnMachines(ctx context.Context, instanceID string) error {
	row, err := r.loadRow(ctx, instanceID)
	if err != nil {
		return err
	}
	if row.RunOn != runOnPlatform {
		return &service.PackageRejectedError{Msg: "this MCP server runs on a machine of its workspace, which runs a command server " +
			"on the mcp-base image without importing its package"}
	}
	return nil
}
