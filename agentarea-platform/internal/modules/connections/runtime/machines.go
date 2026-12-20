package runtime

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/gateway"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/store"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/workload"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/service"
	dataplanesapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
)

// Machines are the workspaces' own machines (ADR-0075). A workload placed on
// one runs there until it stops: it is neither metered nor billed, so no
// spec hook, lifecycle participant or operation observer sees it.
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

const noDataplaneRetry = 5 * time.Second

// NoDataplaneError is a workspace that runs its workloads on its own machines
// with none of them connected, its workload's machine reconnecting, or on a
// deployment without data planes: the workload never falls back to the
// platform.
type NoDataplaneError struct {
	WorkspaceID string
	// Off: the deployment has no data planes.
	Off bool
	// Reconnecting: the workload's machine lost its socket within the grace;
	// the workload stays bound to it.
	Reconnecting bool
}

func (e *NoDataplaneError) Error() string {
	if e.Reconnecting {
		return "the data plane running this MCP server is reconnecting"
	}
	if e.Off {
		return "this workspace runs its MCP servers on its own data planes, which are not enabled on this deployment"
	}
	return "no data plane of this workspace is connected"
}

// FailureReason is what the caller is told.
func (e *NoDataplaneError) FailureReason() string { return e.Error() }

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

// place decides, under the instance's lock and before it starts, where its
// workload runs: on the machine it is bound to while its workload lives
// there, else where its workspace runs workloads now. A workspace on its own
// machines never falls back to the platform.
// avoid is a machine that could not be reached on this call.
func (r *Runtime) place(ctx context.Context, inst *instance, avoid string) error {
	if r.d.Machines == nil {
		return r.stranded(ctx, inst.WorkspaceID)
	}
	// The instance was loaded before its lock: read where it is bound now.
	row, err := r.loadRow(ctx, inst.ID)
	if err != nil {
		return err
	}
	inst.DataplaneID, inst.State, inst.at = "", row.LifecycleState, nil
	if row.DataplaneID.Valid {
		inst.DataplaneID = row.DataplaneID.UUID.String()
	}
	if inst.DataplaneID != "" {
		if live(inst.State) {
			err := r.d.Machines.Placement.Usable(ctx, inst.WorkspaceID, inst.DataplaneID)
			if err == nil {
				return r.reach(inst, inst.DataplaneID)
			}
			if errors.Is(err, dataplanesapi.ErrReconnecting) {
				return &NoDataplaneError{WorkspaceID: inst.WorkspaceID, Reconnecting: true}
			}
			if !errors.Is(err, dataplanesapi.ErrUnavailable) {
				return fmt.Errorf("check data plane %s: %w", inst.DataplaneID, err)
			}
			r.d.Log.WarnContext(ctx, "an MCP workload's data plane is gone; placing it again", "instance_id", inst.ID,
				"dataplane_id", inst.DataplaneID, "reason", err.Error())
			if err := r.release(ctx, inst.ID); err != nil {
				return err
			}
		} else if err := r.leave(ctx, inst); err != nil {
			return err
		}
		inst.DataplaneID, inst.State = "", "dormant"
	}
	p, err := r.d.Machines.Placement.Placement(ctx, inst.WorkspaceID)
	if err != nil {
		return fmt.Errorf("read where workspace %s runs workloads: %w", inst.WorkspaceID, err)
	}
	if !p.OnMachines || live(inst.State) {
		return nil
	}
	candidates := slices.DeleteFunc(slices.Clone(p.Connected), func(id string) bool { return id == avoid })
	if len(candidates) == 0 {
		return &NoDataplaneError{WorkspaceID: inst.WorkspaceID}
	}
	chosen, err := r.leastLoaded(ctx, candidates)
	if err != nil {
		return err
	}
	if err := r.bind(ctx, inst.ID, chosen); err != nil {
		return err
	}
	r.d.Log.InfoContext(ctx, "MCP workload placed on a data plane", "instance_id", inst.ID, "dataplane_id", chosen)
	return r.reach(inst, chosen)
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

func (r *Runtime) leastLoaded(ctx context.Context, ids []string) (string, error) {
	uids := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		u, err := uuid.Parse(id)
		if err != nil {
			return "", fmt.Errorf("data plane id %q: %w", id, err)
		}
		uids = append(uids, u)
	}
	load := map[string]int64{}
	if err := r.readQ(ctx, func(s *store.Queries) error {
		rows, err := s.DataplaneLoad(ctx, uids)
		for _, row := range rows {
			load[row.DataplaneID.String()] = row.N
		}
		return err
	}); err != nil {
		return "", fmt.Errorf("count data plane workloads: %w", err)
	}
	best, bestLoad := "", int64(-1)
	for _, id := range ids {
		if n := load[id]; bestLoad < 0 || n < bestLoad {
			best, bestLoad = id, n
		}
	}
	return best, nil
}

func (r *Runtime) bind(ctx context.Context, instanceID, machineID string) error {
	id, err := parseID(instanceID)
	if err != nil {
		return err
	}
	m, err := uuid.Parse(machineID)
	if err != nil {
		return fmt.Errorf("data plane id %q: %w", machineID, err)
	}
	return r.d.DB.Global().Write(ctx, func(ctx context.Context, q db.Querier) error {
		return store.New(q).BindDataplane(ctx, store.BindDataplaneParams{InstanceID: id, DataplaneID: uuid.NullUUID{UUID: m, Valid: true}})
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
			err = r.removeUnbound(ctx, machineID, id, remove)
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

// stranded refuses, on a deployment without data planes, a workspace that
// chose its own machines.
func (r *Runtime) stranded(ctx context.Context, workspaceID string) error {
	if r.d.Stranded == nil {
		return nil
	}
	on, err := r.d.Stranded(ctx, workspaceID)
	if err != nil {
		return fmt.Errorf("read where workspace %s runs workloads: %w", workspaceID, err)
	}
	if on {
		return &NoDataplaneError{WorkspaceID: workspaceID, Off: true}
	}
	return nil
}

// refuseImportOnMachines: an npx/uvx server of a workspace on its own
// machines runs there as a command on the mcp-base image. Import builds an
// image on the platform's side, which a machine may not be able to pull.
func (r *Runtime) refuseImportOnMachines(ctx context.Context, instanceID string) error {
	if r.d.Machines == nil {
		return nil
	}
	l, err := r.load(ctx, instanceID)
	if err != nil {
		return err
	}
	p, err := r.d.Machines.Placement.Placement(ctx, l.target.WorkspaceID)
	if err != nil {
		return err
	}
	if p.OnMachines {
		return &service.PackageRejectedError{Msg: "the workspace runs its MCP servers on its own data planes, which run a command server " +
			"on the mcp-base image without importing its package"}
	}
	return nil
}
