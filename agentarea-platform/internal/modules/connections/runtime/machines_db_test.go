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

// fakeMachines is the workspaces' machines: which run on them, which are connected.
type fakeMachines struct {
	mu        sync.Mutex
	on        bool
	connected []string
	down      bool
	backends  map[string]*fakeMachine
	auth      *dataplanesapi.RegistryAuth
	authErr   error
	asked     []string
	// reconnecting lost their socket within the grace.
	reconnecting []string
}

func (f *fakeMachines) PullAuth(_ context.Context, _ string, image string) (*dataplanesapi.RegistryAuth, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, image)
	return f.auth, f.authErr
}

func (f *fakeMachines) Placement(context.Context, string) (dataplanesapi.Placement, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.down {
		return dataplanesapi.Placement{}, errors.New("graph unreachable")
	}
	if !f.on {
		return dataplanesapi.Placement{}, nil
	}
	return dataplanesapi.Placement{OnMachines: true, Connected: slices.Clone(f.connected)}, nil
}

func (f *fakeMachines) Usable(_ context.Context, _ string, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.down {
		return errors.New("graph unreachable")
	}
	if slices.Contains(f.reconnecting, id) {
		return fmt.Errorf("%w: %s", dataplanesapi.ErrReconnecting, id)
	}
	if !slices.Contains(f.connected, id) {
		return fmt.Errorf("%w: %s", dataplanesapi.ErrUnavailable, id)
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
	target, err := g.r.Load(context.Background(), id.String())
	if err != nil {
		g.t.Fatal(err)
	}
	return g.r.Admit(context.Background(), target, uuid.NewString(), &gateway.ColdStart{})
}

func (g *dbRig) boundMachine(id uuid.UUID) string {
	g.t.Helper()
	var m *string
	g.scan(`SELECT dataplane_id::text FROM mcp_runtime_instances WHERE instance_id = $1`, []any{id}, &m)
	if m == nil {
		return ""
	}
	return *m
}

func TestAWorkspaceOnThePlatformNeverReachesAMachine(t *testing.T) {
	m := uuid.NewString()
	g, fm, rec, _ := newMachineRig(t, m)
	id := g.instance()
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

func TestAWorkspaceOnItsMachinesRunsOnOneAndIsNotMetered(t *testing.T) {
	m := uuid.NewString()
	g, fm, rec, obs := newMachineRig(t, m)
	fm.on = true
	id := g.instance()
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
	if creates, _ := fm.backends[m].counts(); creates != 1 {
		t.Fatalf("the machine created %d workloads", creates)
	}
	if len(rec.transitions) != 0 || rec.hooked != 0 || len(obs.operations) != 0 || len(obs.boundaries) != 0 {
		t.Fatalf("a workload on a machine was metered: %v hooked %d %v %v", rec.transitions, rec.hooked, obs.operations, obs.boundaries)
	}
}

func TestWithNoMachineConnectedTheWorkloadNeverFallsBackToThePlatform(t *testing.T) {
	g, fm, _, _ := newMachineRig(t)
	fm.on = true
	id := g.instance()
	_, err := g.admit(id)
	var none *NoDataplaneError
	if !errors.As(err, &none) || err.Error() != "no data plane of this workspace is connected" {
		t.Fatalf("err %v", err)
	}
	var reason interface{ FailureReason() string }
	if !errors.As(err, &reason) {
		t.Fatal("the refusal carries no caller-safe reason")
	}
	if creates, _ := g.backend.counts(); creates != 0 {
		t.Fatal("fell back to the platform")
	}
}

func TestAnUnreachableGraphRefusesPlacement(t *testing.T) {
	g, fm, _, _ := newMachineRig(t, uuid.NewString())
	fm.on, fm.down = true, true
	if _, err := g.admit(g.instance()); err == nil {
		t.Fatal("placed without the graph")
	}
	if creates, _ := g.backend.counts(); creates != 0 {
		t.Fatal("fell back to the platform")
	}
}

func TestTheLeastLoadedMachineIsChosen(t *testing.T) {
	busy, idle := uuid.NewString(), uuid.NewString()
	g, fm, _, _ := newMachineRig(t, busy, idle)
	fm.on = true
	for range 2 {
		other := g.instance()
		if err := g.r.bind(context.Background(), other.String(), busy); err != nil {
			t.Fatal(err)
		}
	}
	id := g.instance()
	if _, err := g.admit(id); err != nil {
		t.Fatal(err)
	}
	if g.boundMachine(id) != idle {
		t.Fatalf("bound to %s, want the idle %s", g.boundMachine(id), idle)
	}
}

func TestARunningPlatformWorkloadStaysUntilItStops(t *testing.T) {
	m := uuid.NewString()
	g, fm, _, _ := newMachineRig(t, m)
	id := g.instance()
	if _, err := g.admit(id); err != nil {
		t.Fatal(err)
	}
	fm.on = true
	adm, err := g.admit(id)
	if err != nil {
		t.Fatal(err)
	}
	if adm.Remote || g.boundMachine(id) != "" {
		t.Fatalf("a live platform workload moved: %+v", adm)
	}
}

func TestABoundWorkloadStaysOnItsMachineAndStoppingUnbindsIt(t *testing.T) {
	m := uuid.NewString()
	g, fm, _, _ := newMachineRig(t, m)
	fm.on = true
	id := g.instance()
	if _, err := g.admit(id); err != nil {
		t.Fatal(err)
	}
	g.exec(`DELETE FROM mcp_runtime_request_leases WHERE instance_id = $1`, id)
	fm.on = false
	adm, err := g.admit(id)
	if err != nil {
		t.Fatal(err)
	}
	if !adm.Remote || g.boundMachine(id) != m {
		t.Fatalf("a live machine workload moved: %+v", adm)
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

func TestALostMachineReleasesItsWorkloadsAndTheNextCallPlacesAgain(t *testing.T) {
	gone, other := uuid.NewString(), uuid.NewString()
	g, fm, rec, _ := newMachineRig(t, gone)
	fm.on = true
	id := g.instance()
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
	adm, err := g.admit(id)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(adm.Upstream, dataplanesapi.BaseURL(other)) || g.boundMachine(id) != other {
		t.Fatalf("placed again at %s bound %q", adm.Upstream, g.boundMachine(id))
	}
}

func TestABoundWorkloadWhoseMachineIsGoneIsPlacedAgainOnTheNextCall(t *testing.T) {
	gone, other := uuid.NewString(), uuid.NewString()
	g, fm, _, _ := newMachineRig(t, gone)
	fm.on = true
	id := g.instance()
	if _, err := g.admit(id); err != nil {
		t.Fatal(err)
	}
	g.exec(`DELETE FROM mcp_runtime_request_leases WHERE instance_id = $1`, id)
	fm.connected = []string{other}
	adm, err := g.admit(id)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(adm.Upstream, dataplanesapi.BaseURL(other)) || g.boundMachine(id) != other {
		t.Fatalf("placed at %s bound %q", adm.Upstream, g.boundMachine(id))
	}
}

func TestAReconnectedMachineDropsTheWorkloadsNoLongerBoundToIt(t *testing.T) {
	m := uuid.NewString()
	g, fm, _, _ := newMachineRig(t, m)
	fm.on = true
	id := g.instance()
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
	fm.on = true
	id := g.instance()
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

func TestPackagesAreNotImportedForAWorkspaceOnItsMachines(t *testing.T) {
	g, fm, _, _ := newMachineRig(t)
	g.r.packages = refusingPackages{}
	fm.on = true
	_, err := g.r.ImportPackage(context.Background(), g.instance().String())
	var rejected *service.PackageRejectedError
	if !errors.As(err, &rejected) {
		t.Fatalf("err %v", err)
	}
}

type refusingPackages struct{}

func (refusingPackages) Import(context.Context, string) (service.ImportedPackage, error) {
	return service.ImportedPackage{}, errors.New("imported")
}

func TestHealthOfAWorkloadOnAMachineAsksTheMachine(t *testing.T) {
	m := uuid.NewString()
	g, fm, _, _ := newMachineRig(t, m)
	fm.on = true
	id := g.instance()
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
	fm.on = true
	fm.auth = &dataplanesapi.RegistryAuth{Registry: "ghcr.io", Username: "bot", Password: "tok"}
	if _, err := g.admit(g.instance()); err != nil {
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
	fm.on = true
	down := errors.New("secret store down")
	fm.authErr = down
	if _, err := g.admit(g.instance()); !errors.Is(err, down) {
		t.Fatalf("err %v", err)
	}
	if creates, _ := fm.backends[m].counts(); creates != 0 {
		t.Fatal("the machine pulled anonymously after its credential failed")
	}
}

func TestAWorkloadBoundWhileItsMachineReconnectsIsKept(t *testing.T) {
	m := uuid.NewString()
	g, fm, _, _ := newMachineRig(t, m)
	fm.on = true
	id := g.instance()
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
			return g.r.bind(ctx, id.String(), m)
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
	fm.on = true
	id := g.instance()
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

func TestAMachineThatCannotBeReachedIsPassedOverWithoutABackoff(t *testing.T) {
	unreachable, other := uuid.NewString(), uuid.NewString()
	g, fm, _, _ := newMachineRig(t, unreachable, other)
	fm.on = true
	fm.backends[unreachable] = &fakeMachine{id: unreachable, fakeBackend: fakeBackend{
		statuses: []statusReply{{err: fmt.Errorf("%w: its holder cannot be reached", dataplanesapi.ErrUnavailable)}},
	}}
	id := g.instance()
	adm, err := g.admit(id)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(adm.Upstream, dataplanesapi.BaseURL(other)) || g.boundMachine(id) != other {
		t.Fatalf("placed at %s bound %q", adm.Upstream, g.boundMachine(id))
	}
	if err := g.r.startBackoff(id.String()); err != nil {
		t.Fatalf("an unreachable machine held the workload back: %v", err)
	}
}

// A deployment without data planes refuses a workspace that chose its
// machines, and starts every other workspace's workloads on the platform.
func TestWithoutDataPlanesAWorkspaceOnItsMachinesIsRefusedNotStartedOnThePlatform(t *testing.T) {
	stranded := map[string]bool{}
	g := newDBRig(t, func(d *Deps) {
		d.Stranded = func(_ context.Context, ws string) (bool, error) { return stranded[ws], nil }
	})
	g.backend.statuses = []statusReply{{err: workload.ErrNotFound}, {status: "running", internalURL: listening(t)}}
	stranded[g.ws] = true
	_, err := g.admit(g.instance())
	var none *NoDataplaneError
	if !errors.As(err, &none) || !strings.Contains(err.Error(), "not enabled on this deployment") {
		t.Fatalf("err %v", err)
	}
	if creates, _ := g.backend.counts(); creates != 0 {
		t.Fatal("a workspace on its machines started on the platform")
	}
	stranded[g.ws] = false
	if adm, err := g.admit(g.instance()); err != nil || adm.Remote {
		t.Fatalf("a workspace on the platform: %+v %v", adm, err)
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
	fm.on = true
	id := g.instance()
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
	fm.on = true
	id := g.instance()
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
// workload: it starts on another at once.
func TestAMachineLostWhileTheWorkloadStartsIsPassedOverWithoutABackoff(t *testing.T) {
	lost, other := uuid.NewString(), uuid.NewString()
	g, fm, _, _ := newMachineRig(t, lost, other)
	fm.on = true
	fm.backends[lost] = &fakeMachine{id: lost, fakeBackend: fakeBackend{statuses: []statusReply{
		{err: workload.ErrNotFound}, {err: fmt.Errorf("%w: its socket ended", dataplanesapi.ErrUnavailable)},
	}}}
	id := g.instance()
	adm, err := g.admit(id)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(adm.Upstream, dataplanesapi.BaseURL(other)) || g.boundMachine(id) != other {
		t.Fatalf("placed at %s bound %q", adm.Upstream, g.boundMachine(id))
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
	fm.on = true
	own := g.instance()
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
