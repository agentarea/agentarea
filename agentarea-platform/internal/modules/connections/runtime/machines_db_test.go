package runtime

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/gateway"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/workload"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/service"
	dataplanesapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
)

// fakeMachines is the workspaces' machines: which are connected, which revoked.
type fakeMachines struct {
	mu        sync.Mutex
	connected []string
	down      bool
	backends  map[string]*fakeMachine
	auth      *dataplanesapi.RegistryAuth
	authErr   error
	asked     []string
	// reconnecting lost their socket within the grace.
	reconnecting []string
	// revoked are revoked, gone or not the workspace's.
	revoked []string
	// cands are what Candidates answers, candErr its refusal.
	cands   []dataplanesapi.Candidate
	candErr error
}

func (f *fakeMachines) Candidates(context.Context, string) ([]dataplanesapi.Candidate, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.down {
		return nil, errors.New("graph unreachable")
	}
	return slices.Clone(f.cands), f.candErr
}

// candidate is machine id reporting total and available memory and a
// default workload limit.
func candidate(id string, total, available, def int64) dataplanesapi.Candidate {
	return dataplanesapi.Candidate{ID: id, Name: id, Capacity: dataplanesapi.Capacity{MemoryTotalBytes: total,
		MemoryAvailableBytes: available, DefaultMemoryBytes: def}}
}

func (f *fakeMachines) PullAuth(_ context.Context, _ string, image string) (*dataplanesapi.RegistryAuth, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, image)
	return f.auth, f.authErr
}

func (f *fakeMachines) Usable(_ context.Context, _ string, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.down {
		return errors.New("graph unreachable")
	}
	if slices.Contains(f.revoked, id) {
		return fmt.Errorf("%w: data plane %s is revoked or gone", dataplanesapi.ErrUnavailable, id)
	}
	if slices.Contains(f.reconnecting, id) {
		return fmt.Errorf("%w: %s", dataplanesapi.ErrReconnecting, id)
	}
	if !slices.Contains(f.connected, id) {
		return fmt.Errorf("%w: %s", dataplanesapi.ErrNotConnected, id)
	}
	return nil
}

func (f *fakeMachines) backend(id string) (MachineBackend, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	b, ok := f.backends[id]
	if !ok {
		b = &fakeMachine{id: id}
		b.statuses = []statusReply{{err: workload.ErrNotFound}, {status: "running"}}
		f.backends[id] = b
	}
	return b, nil
}

type fakeMachine struct {
	fakeBackend
	id      string
	running []string
	removed []string
}

func (m *fakeMachine) InstanceProxyURL(instanceID string) string {
	return dataplanesapi.BaseURL(m.id) + "/dataplane/v1/instances/" + instanceID + "/proxy/mcp"
}

func (m *fakeMachine) Authorize(r *http.Request) bool {
	return strings.HasPrefix(r.URL.String(), dataplanesapi.BaseURL(m.id))
}

func (m *fakeMachine) Instances(context.Context) ([]string, error) { return m.running, nil }

func (m *fakeMachine) Delete(ctx context.Context, id string) error {
	m.mu.Lock()
	m.removed = append(m.removed, id)
	m.mu.Unlock()
	return m.fakeBackend.Delete(ctx, id)
}

type recordedChange struct {
	transitions []Transition
	hooked      int
}

func newMachineRig(t *testing.T, connected ...string) (*dbRig, *fakeMachines, *recordedChange, *recordingObserver) {
	t.Helper()
	fm := &fakeMachines{connected: connected, backends: map[string]*fakeMachine{}}
	rec := &recordedChange{}
	obs := &recordingObserver{}
	var mu sync.Mutex
	g := newDBRig(t, func(d *Deps) {
		d.Machines = &Machines{Placement: fm, Backend: fm.backend}
		d.Participant = func(_ context.Context, _ db.Querier, c LifecycleChange) error {
			mu.Lock()
			rec.transitions = append(rec.transitions, c.Transition)
			mu.Unlock()
			return nil
		}
		d.Observers = []Observer{obs}
		d.SpecHook = func(context.Context, string, string, *workload.Spec) error {
			mu.Lock()
			rec.hooked++
			mu.Unlock()
			return nil
		}
	})
	g.backend.statuses = []statusReply{{err: workload.ErrNotFound}, {status: "running", internalURL: listening(t)}}
	return g, fm, rec, obs
}

func (g *dbRig) admit(id uuid.UUID) (gateway.Admission, error) {
	g.t.Helper()
	target, err := g.r.Load(context.Background(), id.String(), "")
	if err != nil {
		g.t.Fatal(err)
	}
	return g.r.Admit(context.Background(), target, uuid.NewString(), &gateway.ColdStart{})
}

// runOn names machine m as the connection's machine; "" runs it on the
// platform (ADR-0077).
func (g *dbRig) runOn(id uuid.UUID, m string) {
	g.t.Helper()
	if m == "" {
		g.exec(`UPDATE mcp_server_instances SET run_on = 'platform', dataplane_id = NULL WHERE id = $1`, id)
		return
	}
	g.machineRow(m)
	g.exec(`UPDATE mcp_server_instances SET run_on = 'machine', dataplane_id = $2 WHERE id = $1`, id, m)
}

// runOnAny runs the connection on any of the workspace's machines.
func (g *dbRig) runOnAny(id uuid.UUID) {
	g.t.Helper()
	g.exec(`UPDATE mcp_server_instances SET run_on = 'machines', dataplane_id = NULL WHERE id = $1`, id)
}

func (g *dbRig) machineRow(m string) {
	g.t.Helper()
	g.exec(`INSERT INTO dataplanes (id, workspace_id, name, key_hash, key_prefix, created_at) VALUES ($1::uuid, $2, 'box', $1::text, 'aadpk_', now())
		ON CONFLICT (id) DO NOTHING`, m, g.ws)
}

// instanceOn inserts a docker instance whose connection names machine m.
func (g *dbRig) instanceOn(m string) uuid.UUID {
	g.t.Helper()
	id := g.instance()
	g.runOn(id, m)
	return id
}

func (g *dbRig) boundMachine(id uuid.UUID) string {
	g.t.Helper()
	var m *string
	g.scan(`SELECT (SELECT dataplane_id::text FROM mcp_runtime_instances WHERE instance_id = $1)`, []any{id}, &m)
	if m == nil {
		return ""
	}
	return *m
}

func TestAConnectionWithoutAMachineRunsOnThePlatformThoughMachinesAreConnected(t *testing.T) {
	m := uuid.NewString()
	g, fm, rec, _ := newMachineRig(t, m)
	id := g.instance()
	g.instanceOn(m)
	adm, err := g.admit(id)
	if err != nil {
		t.Fatal(err)
	}
	if adm.Remote || g.boundMachine(id) != "" || len(fm.backends) != 0 {
		t.Fatalf("admission %+v bound %q", adm, g.boundMachine(id))
	}
	if len(rec.transitions) == 0 || rec.hooked != 1 {
		t.Fatalf("a platform workload was not metered: %v hooked %d", rec.transitions, rec.hooked)
	}
}

func TestAConnectionOnAMachineRunsThereAndIsNotMetered(t *testing.T) {
	m, other := uuid.NewString(), uuid.NewString()
	g, fm, rec, obs := newMachineRig(t, other, m)
	id := g.instanceOn(m)
	adm, err := g.admit(id)
	if err != nil {
		t.Fatal(err)
	}
	if !adm.Remote || !strings.HasPrefix(adm.Upstream, dataplanesapi.BaseURL(m)) || g.boundMachine(id) != m {
		t.Fatalf("admission %+v bound %q", adm, g.boundMachine(id))
	}
	if creates, _ := g.backend.counts(); creates != 0 {
		t.Fatal("the platform's backend created the workload")
	}
	if creates, _ := fm.backends[m].counts(); creates != 1 || fm.backends[other] != nil {
		t.Fatalf("the machine created %d workloads; another machine was reached: %v", creates, fm.backends[other] != nil)
	}
	if len(rec.transitions) != 0 || rec.hooked != 0 || len(obs.operations) != 0 || len(obs.boundaries) != 0 {
		t.Fatalf("a workload on a machine was metered: %v hooked %d %v %v", rec.transitions, rec.hooked, obs.operations, obs.boundaries)
	}
}

func TestAConnectionsMachineOfflineIsAnErrorNeverThePlatformNorAnotherMachine(t *testing.T) {
	m, other := uuid.NewString(), uuid.NewString()
	g, fm, _, _ := newMachineRig(t, other)
	id := g.instanceOn(m)
	_, err := g.admit(id)
	var none *NoDataplaneError
	if !errors.As(err, &none) || none.Reconnecting || err.Error() != "the machine this MCP server runs on is not connected" {
		t.Fatalf("err %v", err)
	}
	var reason interface{ FailureReason() string }
	if !errors.As(err, &reason) {
		t.Fatal("the refusal carries no caller-safe reason")
	}
	if creates, _ := g.backend.counts(); creates != 0 {
		t.Fatal("fell back to the platform")
	}
	if fm.backends[other] != nil || g.boundMachine(id) != "" {
		t.Fatalf("moved to another machine: bound %q", g.boundMachine(id))
	}
	if err := g.r.startBackoff(id.String()); err != nil {
		t.Fatalf("an offline machine held the workload back: %v", err)
	}
}

func TestARevokedOrForeignMachineIsAnErrorNeverThePlatform(t *testing.T) {
	m := uuid.NewString()
	g, fm, _, _ := newMachineRig(t, m)
	fm.revoked = []string{m}
	id := g.instanceOn(m)
	_, err := g.admit(id)
	var none *NoDataplaneError
	if !errors.As(err, &none) || !strings.Contains(err.Error(), "revoked") {
		t.Fatalf("err %v", err)
	}
	if creates, _ := g.backend.counts(); creates != 0 || g.boundMachine(id) != "" {
		t.Fatalf("started elsewhere: platform creates %d, bound %q", creates, g.boundMachine(id))
	}
}

func TestAnUnreachableGraphRefusesPlacement(t *testing.T) {
	m := uuid.NewString()
	g, fm, _, _ := newMachineRig(t, m)
	fm.down = true
	if _, err := g.admit(g.instanceOn(m)); err == nil {
		t.Fatal("placed without the graph")
	}
	if creates, _ := g.backend.counts(); creates != 0 {
		t.Fatal("fell back to the platform")
	}
}

// The connection's service stops a workload whose placement changes; one an
// admission started in between, from the placement it read before the
// change, moves on the next call (ADR-0077).
func TestAPlatformWorkloadStartedAsItsConnectionMovedMovesOnTheNextCall(t *testing.T) {
	m := uuid.NewString()
	g, fm, rec, _ := newMachineRig(t, m)
	id := g.instance()
	if _, err := g.admit(id); err != nil {
		t.Fatal(err)
	}
	g.exec(`DELETE FROM mcp_runtime_request_leases WHERE instance_id = $1`, id)
	g.runOn(id, m)
	adm, err := g.admit(id)
	if err != nil || !adm.Remote || g.boundMachine(id) != m {
		t.Fatalf("still on the platform: %+v %v bound %q", adm, err, g.boundMachine(id))
	}
	if _, deletes := g.backend.counts(); deletes != 1 {
		t.Fatalf("the platform deleted %d workloads", deletes)
	}
	if creates, _ := fm.backends[m].counts(); creates != 1 {
		t.Fatalf("the machine created %d workloads", creates)
	}
	if !slices.Contains(rec.transitions, TransitionRetired) {
		t.Fatalf("the platform workload's end was not recorded: %v", rec.transitions)
	}
}

func TestAMachineWorkloadStartedAsItsConnectionMovedMovesOnTheNextCall(t *testing.T) {
	a, b := uuid.NewString(), uuid.NewString()
	g, fm, _, _ := newMachineRig(t, a, b)
	id := g.instanceOn(a)
	if _, err := g.admit(id); err != nil {
		t.Fatal(err)
	}
	g.exec(`DELETE FROM mcp_runtime_request_leases WHERE instance_id = $1`, id)
	g.runOn(id, b)
	adm, err := g.admit(id)
	if err != nil || !strings.HasPrefix(adm.Upstream, dataplanesapi.BaseURL(b)) || g.boundMachine(id) != b {
		t.Fatalf("not on the new machine: %+v %v bound %q", adm, err, g.boundMachine(id))
	}
	if !slices.Contains(fm.backends[a].removed, id.String()) {
		t.Fatal("the old machine still runs the workload")
	}
	g.exec(`DELETE FROM mcp_runtime_request_leases WHERE instance_id = $1`, id)
	g.runOn(id, "")
	adm, err = g.admit(id)
	if err != nil || adm.Remote || g.boundMachine(id) != "" {
		t.Fatalf("not on the platform: %+v %v bound %q", adm, err, g.boundMachine(id))
	}
	if !slices.Contains(fm.backends[b].removed, id.String()) {
		t.Fatal("the machine still runs the workload")
	}
}

// A machine that cannot be reached removes the workload when it connects
// again (Connected); the workload starts where its connection now says.
func TestAWorkloadMovesOffAnUnreachableMachine(t *testing.T) {
	m := uuid.NewString()
	g, fm, _, _ := newMachineRig(t, m)
	id := g.instanceOn(m)
	if _, err := g.admit(id); err != nil {
		t.Fatal(err)
	}
	g.exec(`DELETE FROM mcp_runtime_request_leases WHERE instance_id = $1`, id)
	g.runOn(id, "")
	fm.connected = nil
	adm, err := g.admit(id)
	if err != nil || adm.Remote || g.boundMachine(id) != "" {
		t.Fatalf("not on the platform: %+v %v bound %q", adm, err, g.boundMachine(id))
	}
	if slices.Contains(fm.backends[m].removed, id.String()) {
		t.Fatal("an unreachable machine was asked to remove it")
	}
}

// A workload serving a call keeps serving until its calls end.
func TestAWorkloadWithACallInFlightMovesOnceItsCallsEnd(t *testing.T) {
	m := uuid.NewString()
	g, fm, _, _ := newMachineRig(t, m)
	id := g.instance()
	if _, err := g.admit(id); err != nil {
		t.Fatal(err)
	}
	g.runOn(id, m)
	adm, err := g.admit(id)
	if err != nil || adm.Remote || g.boundMachine(id) != "" || fm.backends[m] != nil {
		t.Fatalf("moved under a live call: %+v %v bound %q", adm, err, g.boundMachine(id))
	}
	g.exec(`DELETE FROM mcp_runtime_request_leases WHERE instance_id = $1`, id)
	if adm, err := g.admit(id); err != nil || !adm.Remote || g.boundMachine(id) != m {
		t.Fatalf("after the calls ended: %+v %v bound %q", adm, err, g.boundMachine(id))
	}
}

func TestAStoppedWorkloadStartsWhereItsConnectionNowSays(t *testing.T) {
	a, b := uuid.NewString(), uuid.NewString()
	g, fm, _, _ := newMachineRig(t, a, b)
	id := g.instanceOn(a)
	if _, err := g.admit(id); err != nil {
		t.Fatal(err)
	}
	g.exec(`DELETE FROM mcp_runtime_request_leases WHERE instance_id = $1`, id)
	if err := g.r.Retire(context.Background(), id.String()); err != nil {
		t.Fatal(err)
	}
	g.runOn(id, b)
	adm, err := g.admit(id)
	if err != nil || !strings.HasPrefix(adm.Upstream, dataplanesapi.BaseURL(b)) || g.boundMachine(id) != b {
		t.Fatalf("on the new machine: %+v %v bound %q", adm, err, g.boundMachine(id))
	}
	g.exec(`DELETE FROM mcp_runtime_request_leases WHERE instance_id = $1`, id)
	if err := g.r.Retire(context.Background(), id.String()); err != nil {
		t.Fatal(err)
	}
	g.runOn(id, "")
	adm, err = g.admit(id)
	if err != nil || adm.Remote || g.boundMachine(id) != "" {
		t.Fatalf("back on the platform: %+v %v bound %q", adm, err, g.boundMachine(id))
	}
	if creates, _ := g.backend.counts(); creates != 1 {
		t.Fatalf("the platform created %d workloads", creates)
	}
	if creates, _ := fm.backends[a].counts(); creates != 1 {
		t.Fatalf("the first machine created %d workloads", creates)
	}
}

func TestStoppingAWorkloadOnItsMachineUnbindsIt(t *testing.T) {
	m := uuid.NewString()
	g, fm, _, _ := newMachineRig(t, m)
	id := g.instanceOn(m)
	if _, err := g.admit(id); err != nil {
		t.Fatal(err)
	}
	g.exec(`DELETE FROM mcp_runtime_request_leases WHERE instance_id = $1`, id)
	adm, err := g.admit(id)
	if err != nil || !adm.Remote || g.boundMachine(id) != m {
		t.Fatalf("a live machine workload moved: %+v %v", adm, err)
	}
	g.exec(`DELETE FROM mcp_runtime_request_leases WHERE instance_id = $1`, id)
	if err := g.r.Retire(context.Background(), id.String()); err != nil {
		t.Fatal(err)
	}
	if _, deletes := fm.backends[m].counts(); deletes != 1 {
		t.Fatalf("the machine deleted %d workloads", deletes)
	}
	if s, _ := g.state(id); s != "dormant" || g.boundMachine(id) != "" {
		t.Fatalf("state %s bound %q", s, g.boundMachine(id))
	}
}

func TestALostMachineReleasesItsWorkloadsAndTheNextCallWaitsForIt(t *testing.T) {
	gone, other := uuid.NewString(), uuid.NewString()
	g, fm, rec, _ := newMachineRig(t, gone)
	id := g.instanceOn(gone)
	if _, err := g.admit(id); err != nil {
		t.Fatal(err)
	}
	g.exec(`DELETE FROM mcp_runtime_request_leases WHERE instance_id = $1`, id)
	fm.connected = []string{other}
	if err := g.r.Lost(context.Background(), gone); err != nil {
		t.Fatal(err)
	}
	if s, _ := g.state(id); s != "dormant" || g.boundMachine(id) != "" {
		t.Fatalf("after loss: state %s bound %q", s, g.boundMachine(id))
	}
	if len(rec.transitions) != 0 {
		t.Fatalf("releasing a machine workload was metered: %v", rec.transitions)
	}
	var none *NoDataplaneError
	if _, err := g.admit(id); !errors.As(err, &none) || fm.backends[other] != nil {
		t.Fatalf("while the machine is away: %v, another reached %v", err, fm.backends[other] != nil)
	}
	fm.connected = []string{gone}
	adm, err := g.admit(id)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(adm.Upstream, dataplanesapi.BaseURL(gone)) || g.boundMachine(id) != gone {
		t.Fatalf("placed again at %s bound %q", adm.Upstream, g.boundMachine(id))
	}
}

func TestABoundWorkloadWhoseMachineIsRevokedIsReleasedNotMoved(t *testing.T) {
	gone, other := uuid.NewString(), uuid.NewString()
	g, fm, _, _ := newMachineRig(t, gone, other)
	id := g.instanceOn(gone)
	if _, err := g.admit(id); err != nil {
		t.Fatal(err)
	}
	g.exec(`DELETE FROM mcp_runtime_request_leases WHERE instance_id = $1`, id)
	fm.revoked = []string{gone}
	_, err := g.admit(id)
	var none *NoDataplaneError
	if !errors.As(err, &none) {
		t.Fatalf("err %v", err)
	}
	if g.boundMachine(id) != "" || fm.backends[other] != nil {
		t.Fatalf("bound %q, another machine reached %v", g.boundMachine(id), fm.backends[other] != nil)
	}
	if creates, _ := g.backend.counts(); creates != 0 {
		t.Fatal("fell back to the platform")
	}
}

func TestAReconnectedMachineDropsTheWorkloadsNoLongerBoundToIt(t *testing.T) {
	m := uuid.NewString()
	g, fm, _, _ := newMachineRig(t, m)
	id := g.instanceOn(m)
	if _, err := g.admit(id); err != nil {
		t.Fatal(err)
	}
	stale := uuid.NewString()
	b, _ := fm.backend(m)
	machine := b.(*fakeMachine)
	machine.running = []string{id.String(), stale}
	if err := g.r.Connected(context.Background(), g.ws, m); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(machine.removed, []string{stale}) {
		t.Fatalf("removed %v", machine.removed)
	}
}

func TestRetiringAWorkloadOnAnUnreachableMachineLeavesItToTheMachine(t *testing.T) {
	m := uuid.NewString()
	g, fm, _, _ := newMachineRig(t, m)
	id := g.instanceOn(m)
	if _, err := g.admit(id); err != nil {
		t.Fatal(err)
	}
	g.exec(`DELETE FROM mcp_runtime_request_leases WHERE instance_id = $1`, id)
	fm.connected = nil
	if err := g.r.Retire(context.Background(), id.String()); err != nil {
		t.Fatal(err)
	}
	if s, _ := g.state(id); s != "dormant" || g.boundMachine(id) != "" {
		t.Fatalf("state %s bound %q", s, g.boundMachine(id))
	}
}

func TestPackagesAreNotImportedForAConnectionOnAMachine(t *testing.T) {
	g, _, _, _ := newMachineRig(t)
	g.r.packages = refusingPackages{}
	_, err := g.r.ImportPackage(context.Background(), g.instanceOn(uuid.NewString()).String())
	var rejected *service.PackageRejectedError
	if !errors.As(err, &rejected) {
		t.Fatalf("err %v", err)
	}
	anywhere := g.instance()
	g.runOnAny(anywhere)
	if _, err := g.r.ImportPackage(context.Background(), anywhere.String()); !errors.As(err, &rejected) {
		t.Fatalf("a connection on any machine: %v", err)
	}
	if _, err := g.r.ImportPackage(context.Background(), g.instance().String()); errors.As(err, &rejected) || err == nil || err.Error() != "imported" {
		t.Fatalf("a connection on the platform: %v", err)
	}
}

type refusingPackages struct{}

func (refusingPackages) Import(context.Context, string) (service.ImportedPackage, error) {
	return service.ImportedPackage{}, errors.New("imported")
}

func TestHealthOfAWorkloadOnAMachineAsksTheMachine(t *testing.T) {
	m := uuid.NewString()
	g, fm, _, _ := newMachineRig(t, m)
	id := g.instanceOn(m)
	if _, err := g.admit(id); err != nil {
		t.Fatal(err)
	}
	h, err := g.r.Health(context.Background(), id.String())
	if err != nil || !h.Healthy {
		t.Fatalf("%+v %v", h, err)
	}
	fm.connected = nil
	if _, err := g.r.Health(context.Background(), id.String()); !errors.Is(err, service.ErrRuntimeNotRunning) {
		t.Fatalf("an unreachable machine reported %v", err)
	}
}

func TestAWorkloadOnAMachinePullsWithTheWorkspacesCredential(t *testing.T) {
	m := uuid.NewString()
	g, fm, _, _ := newMachineRig(t, m)
	fm.auth = &dataplanesapi.RegistryAuth{Registry: "ghcr.io", Username: "bot", Password: "tok"}
	if _, err := g.admit(g.instanceOn(m)); err != nil {
		t.Fatal(err)
	}
	specs := fm.backends[m].specs
	if len(specs) != 1 || specs[0].PullAuth == nil || *specs[0].PullAuth != *fm.auth || len(fm.asked) != 1 || fm.asked[0] != specs[0].Image {
		t.Fatalf("specs %+v asked %v", specs, fm.asked)
	}
}

func TestAWorkloadOnThePlatformIsNeverSentAWorkspaceCredential(t *testing.T) {
	g, fm, _, _ := newMachineRig(t, uuid.NewString())
	fm.auth = &dataplanesapi.RegistryAuth{Registry: "ghcr.io", Username: "bot", Password: "tok"}
	if _, err := g.admit(g.instance()); err != nil {
		t.Fatal(err)
	}
	if len(g.backend.specs) != 1 || g.backend.specs[0].PullAuth != nil || len(fm.asked) != 0 {
		t.Fatalf("specs %+v asked %v", g.backend.specs, fm.asked)
	}
}

func TestACredentialThatCannotBeResolvedStartsNothing(t *testing.T) {
	m := uuid.NewString()
	g, fm, _, _ := newMachineRig(t, m)
	down := errors.New("secret store down")
	fm.authErr = down
	if _, err := g.admit(g.instanceOn(m)); !errors.Is(err, down) {
		t.Fatalf("err %v", err)
	}
	if creates, _ := fm.backends[m].counts(); creates != 0 {
		t.Fatal("the machine pulled anonymously after its credential failed")
	}
}

func TestAWorkloadBoundWhileItsMachineReconnectsIsKept(t *testing.T) {
	m := uuid.NewString()
	g, fm, _, _ := newMachineRig(t, m)
	id := g.instanceOn(m)
	if _, err := g.admit(id); err != nil {
		t.Fatal(err)
	}
	g.exec(`UPDATE mcp_runtime_instances SET dataplane_id = NULL WHERE instance_id = $1`, id)
	b, _ := fm.backend(m)
	machine := b.(*fakeMachine)
	machine.running = []string{id.String()}
	ctx := context.Background()
	locked, proceed, placed := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		placed <- g.r.withInstanceLock(ctx, id.String(), func(ctx context.Context) error {
			close(locked)
			<-proceed
			return g.r.bind(ctx, id.String(), m, 0)
		})
	}()
	<-locked
	reconciled := make(chan error, 1)
	go func() { reconciled <- g.r.Connected(ctx, g.ws, m) }()
	time.Sleep(300 * time.Millisecond)
	close(proceed)
	if err := <-placed; err != nil {
		t.Fatal(err)
	}
	if err := <-reconciled; err != nil {
		t.Fatal(err)
	}
	if slices.Contains(machine.removed, id.String()) {
		t.Fatal("a workload bound while its machine reconnected was removed")
	}
}

func TestAWorkloadLeftBoundAfterItEndedIsRemovedFromItsMachineFirst(t *testing.T) {
	m := uuid.NewString()
	g, fm, _, _ := newMachineRig(t, m)
	id := g.instanceOn(m)
	if _, err := g.admit(id); err != nil {
		t.Fatal(err)
	}
	g.exec(`DELETE FROM mcp_runtime_request_leases WHERE instance_id = $1`, id)
	g.exec(`UPDATE mcp_runtime_instances SET state = 'failed' WHERE instance_id = $1`, id)
	if _, err := g.admit(id); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(fm.backends[m].removed, id.String()) {
		t.Fatalf("the ended workload was left on its machine: removed %v", fm.backends[m].removed)
	}
}

func TestAMachineThatCannotBeReachedOnStartIsAnErrorWithoutABackoff(t *testing.T) {
	unreachable, other := uuid.NewString(), uuid.NewString()
	g, fm, _, _ := newMachineRig(t, unreachable, other)
	fm.backends[unreachable] = &fakeMachine{id: unreachable, fakeBackend: fakeBackend{
		statuses: []statusReply{{err: fmt.Errorf("%w: its holder cannot be reached", dataplanesapi.ErrUnavailable)}},
	}}
	id := g.instanceOn(unreachable)
	_, err := g.admit(id)
	var none *NoDataplaneError
	if !errors.As(err, &none) {
		t.Fatalf("err %v", err)
	}
	if g.boundMachine(id) != "" || fm.backends[other] != nil {
		t.Fatalf("bound %q, another machine reached %v", g.boundMachine(id), fm.backends[other] != nil)
	}
	if creates, _ := g.backend.counts(); creates != 0 {
		t.Fatal("fell back to the platform")
	}
	if err := g.r.startBackoff(id.String()); err != nil {
		t.Fatalf("an unreachable machine held the workload back: %v", err)
	}
}

// A deployment without data planes refuses a connection that names a
// machine, and starts every other on the platform.
func TestWithoutDataPlanesAConnectionOnAMachineIsRefusedNotStartedOnThePlatform(t *testing.T) {
	g := newDBRig(t, nil)
	g.backend.statuses = []statusReply{{err: workload.ErrNotFound}, {status: "running", internalURL: listening(t)}}
	_, err := g.admit(g.instanceOn(uuid.NewString()))
	var none *NoDataplaneError
	if !errors.As(err, &none) || !strings.Contains(err.Error(), "not enabled on this deployment") {
		t.Fatalf("err %v", err)
	}
	if creates, _ := g.backend.counts(); creates != 0 {
		t.Fatal("a connection on a machine started on the platform")
	}
	if adm, err := g.admit(g.instance()); err != nil || adm.Remote {
		t.Fatalf("a connection on the platform: %+v %v", adm, err)
	}
	if creates, _ := g.backend.counts(); creates != 1 {
		t.Fatalf("the platform created %d workloads", creates)
	}
}

// A call while the machine's socket is down within the grace leaves the
// workload bound to it: the machine keeps it when it is back.
func TestACallDuringASocketBlipLeavesTheWorkloadOnItsMachine(t *testing.T) {
	m := uuid.NewString()
	g, fm, _, _ := newMachineRig(t, m)
	id := g.instanceOn(m)
	if _, err := g.admit(id); err != nil {
		t.Fatal(err)
	}
	g.exec(`DELETE FROM mcp_runtime_request_leases WHERE instance_id = $1`, id)
	fm.connected, fm.reconnecting = nil, []string{m}
	_, err := g.admit(id)
	var none *NoDataplaneError
	if !errors.As(err, &none) || !none.Reconnecting || none.RetryDelay() <= 0 {
		t.Fatalf("err %v", err)
	}
	if s, _ := g.state(id); !live(s) || g.boundMachine(id) != m {
		t.Fatalf("during the blip: state %s bound %q", s, g.boundMachine(id))
	}
	if err := g.r.startBackoff(id.String()); err != nil {
		t.Fatalf("a blip held the workload back: %v", err)
	}
	fm.connected, fm.reconnecting = []string{m}, nil
	machine := fm.backends[m]
	machine.running = []string{id.String()}
	if err := g.r.Connected(context.Background(), g.ws, m); err != nil {
		t.Fatal(err)
	}
	if len(machine.removed) != 0 {
		t.Fatalf("the reconnected machine removed %v", machine.removed)
	}
	adm, err := g.admit(id)
	if err != nil || !strings.HasPrefix(adm.Upstream, dataplanesapi.BaseURL(m)) {
		t.Fatalf("after the blip: %+v %v", adm, err)
	}
	if creates, _ := machine.counts(); creates != 1 {
		t.Fatalf("the workload was created %d times", creates)
	}
}

// A workload bound to a machine whose socket's holder cannot be reached is
// not moved: the machine reconnects to another process.
func TestABoundWorkloadWhoseMachineCannotBeReachedStaysBound(t *testing.T) {
	m, other := uuid.NewString(), uuid.NewString()
	g, fm, _, _ := newMachineRig(t, m, other)
	id := g.instanceOn(m)
	if _, err := g.admit(id); err != nil {
		t.Fatal(err)
	}
	bound := g.boundMachine(id)
	g.exec(`DELETE FROM mcp_runtime_request_leases WHERE instance_id = $1`, id)
	fm.backends[bound].statuses = []statusReply{{err: fmt.Errorf("%w: its holder cannot be reached", dataplanesapi.ErrUnavailable)}}
	fm.backends[bound].calls = 0
	_, err := g.admit(id)
	var none *NoDataplaneError
	if !errors.As(err, &none) || !none.Reconnecting {
		t.Fatalf("err %v", err)
	}
	if s, _ := g.state(id); !live(s) || g.boundMachine(id) != bound {
		t.Fatalf("state %s bound %q", s, g.boundMachine(id))
	}
	if err := g.r.startBackoff(id.String()); err != nil {
		t.Fatalf("an unreachable machine held the workload back: %v", err)
	}
}

// A machine lost while a new workload starts on it is no failure of the
// workload: the workload waits for its machine, on no other.
func TestAMachineLostWhileTheWorkloadStartsIsAnErrorWithoutABackoff(t *testing.T) {
	lost, other := uuid.NewString(), uuid.NewString()
	g, fm, _, _ := newMachineRig(t, lost, other)
	fm.backends[lost] = &fakeMachine{id: lost, fakeBackend: fakeBackend{statuses: []statusReply{
		{err: workload.ErrNotFound}, {err: fmt.Errorf("%w: its socket ended", dataplanesapi.ErrUnavailable)},
	}}}
	id := g.instanceOn(lost)
	_, err := g.admit(id)
	var none *NoDataplaneError
	if !errors.As(err, &none) {
		t.Fatalf("err %v", err)
	}
	if g.boundMachine(id) != "" || fm.backends[other] != nil {
		t.Fatalf("bound %q, another machine reached %v", g.boundMachine(id), fm.backends[other] != nil)
	}
	if err := g.r.startBackoff(id.String()); err != nil {
		t.Fatalf("a lost machine held the workload back: %v", err)
	}
}

// A reconnecting machine reports at most so many workloads; and one of
// another workspace is removed from it without taking that workload's lock.
func TestAReconnectedMachineIsCleanedWithoutTouchingOtherWorkspaces(t *testing.T) {
	m := uuid.NewString()
	g, fm, _, _ := newMachineRig(t, m)
	own := g.instanceOn(m)
	if _, err := g.admit(own); err != nil {
		t.Fatal(err)
	}
	stale := g.instance()
	ws := g.ws
	g.ws = uuid.NewString()
	foreign := g.instance()
	g.ws = ws
	machine := fm.backends[m]
	ctx := context.Background()

	machine.running = make([]string, maxReportedWorkloads+1)
	for i := range machine.running {
		machine.running[i] = uuid.NewString()
	}
	if err := g.r.Connected(ctx, ws, m); err == nil || len(machine.removed) != 0 {
		t.Fatalf("an oversized report was acted on: %v, removed %d", err, len(machine.removed))
	}

	machine.running = []string{own.String(), stale.String(), foreign.String(), "not-an-id"}
	held, release := make(chan struct{}), make(chan struct{})
	go func() {
		_ = g.r.withInstanceLock(ctx, foreign.String(), func(context.Context) error {
			close(held)
			<-release
			return nil
		})
	}()
	<-held
	defer close(release)
	done := make(chan error, 1)
	go func() { done <- g.r.Connected(ctx, ws, m) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cleaning the machine waited on another workspace's workload")
	}
	slices.Sort(machine.removed)
	want := []string{stale.String(), foreign.String(), "not-an-id"}
	slices.Sort(want)
	if !slices.Equal(machine.removed, want) {
		t.Fatalf("removed %v, want %v", machine.removed, want)
	}
}
