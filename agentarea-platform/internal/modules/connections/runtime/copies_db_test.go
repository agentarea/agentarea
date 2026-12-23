package runtime

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/gateway"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/workload"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/service"
	dataplanesapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
)

// host is a machine that runs any number of workloads, each on its own.
type host struct {
	*fakeMachine
	containers map[string]workload.Spec
	restored   map[string][]byte
	held       map[string][]byte
	peekErr    error
}

func (h *host) Create(_ context.Context, s workload.Spec) (workload.Status, error) {
	h.containers[s.InstanceID] = s
	return workload.Status{}, nil
}

func (h *host) Status(_ context.Context, id string) (workload.Status, error) {
	s, ok := h.containers[id]
	if !ok {
		return workload.Status{}, workload.ErrNotFound
	}
	return workload.Status{Status: "running", Labels: map[string]string{
		workload.StatePathLabel: s.StatePath, workload.StateRevisionLabel: s.Labels[workload.StateRevisionLabel], workload.StateCodeLabel: s.Labels[workload.StateCodeLabel]}}, nil
}

func (h *host) Delete(_ context.Context, id string) error {
	delete(h.containers, id)
	return nil
}

func (h *host) Restore(_ context.Context, id string, state []byte) error {
	h.restored[id] = state
	return nil
}

func (h *host) Peek(_ context.Context, id string) ([]byte, error) { return h.held[id], h.peekErr }

func (h *host) Save(context.Context, string) ([]byte, error) {
	return nil, errors.New("a task's copy gave its files back")
}

const copyGiB = int64(1) << 30

// newCopiesRig is a connection that runs a 2 GiB copy per task on a machine
// with free GiB of memory.
func newCopiesRig(t *testing.T, free int64) (*dbRig, *host, *memState, uuid.UUID) {
	t.Helper()
	box := uuid.NewString()
	g, fm, _, _ := newMachineRig(t, box)
	fm.cands = []dataplanesapi.Candidate{candidate(box, free*copyGiB, free*copyGiB, copyGiB)}
	h := &host{fakeMachine: &fakeMachine{id: box}, containers: map[string]workload.Spec{}, restored: map[string][]byte{}}
	g.r.d.Machines = &Machines{Placement: fm, Backend: func(string) (MachineBackend, error) { return h, nil }}
	kept := &memState{files: map[string][]byte{}}
	g.r.d.State = kept
	id := g.instanceOn(box)
	g.exec(`UPDATE mcp_server_instances SET json_spec = '{"image": "ghcr.io/acme/mcp:1", "per_task": true,
		"state": {"path": "/state"}, "resources": {"limits": {"memory": "2g"}}}' WHERE id = $1`, id)
	return g, h, kept, id
}

// call makes one call for task, start to finish.
func (g *dbRig) call(id uuid.UUID, task string) (string, error) {
	g.t.Helper()
	ctx := context.Background()
	target, err := g.r.Load(ctx, id.String(), task)
	if err != nil {
		return "", err
	}
	a, err := g.r.Admit(ctx, target, uuid.NewString(), &gateway.ColdStart{})
	if err != nil {
		return "", err
	}
	return target.InstanceID, a.Lease.Finish(ctx)
}

func full(err error) bool {
	e, ok := errors.AsType[*NoDataplaneError](err)
	return ok && e.NoCapacity()
}

func TestTenTasksShareRoomForFour(t *testing.T) {
	g, h, _, id := newCopiesRig(t, 8)
	tasks := []string{"t0", "t1", "t2", "t3", "t4", "t5", "t6", "t7", "t8", "t9"}
	copies := map[string]bool{}
	for i, task := range tasks {
		c, err := g.call(id, task)
		if i < 4 {
			if err != nil {
				t.Fatalf("%s: %v", task, err)
			}
			copies[c] = true
			continue
		}
		if !full(err) {
			t.Fatalf("%s started past the machine's memory: %v", task, err)
		}
	}
	if len(copies) != 4 || len(h.containers) != 4 {
		t.Fatalf("%d copies in %d containers, want 4", len(copies), len(h.containers))
	}
	again, err := g.call(id, "t0")
	if err != nil || !copies[again] || len(h.containers) != 4 {
		t.Fatalf("a task's next call left its copy: %v, %d containers", err, len(h.containers))
	}
	if err := g.r.ReleaseTask(context.Background(), g.ws, "t0"); err != nil {
		t.Fatal(err)
	}
	if _, err := g.call(id, "t9"); err != nil {
		t.Errorf("the room a finished task left was not given: %v", err)
	}
}

func TestACopyStartsWithTheFilesAndGivesNoneBack(t *testing.T) {
	g, h, kept, id := newCopiesRig(t, 8)
	ctx := context.Background()
	if err := g.r.PushState(ctx, id.String(), tarOf(t, "launch.json", "login")); err != nil {
		t.Fatal(err)
	}
	c, err := g.call(id, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if bodyOf(t, h.restored[c], "launch.json") != "login" {
		t.Error("the copy started without the connection's files")
	}
	if err := g.r.ReleaseTask(ctx, g.ws, "t1"); err != nil {
		t.Fatal(err)
	}
	if len(kept.files) != 1 || g.kept(id) != "login" {
		t.Error("the copy changed the kept files")
	}
}

func TestKeepingATasksFilesGivesThemToLaterTasksAndStopsNone(t *testing.T) {
	g, h, _, id := newCopiesRig(t, 8)
	ctx := context.Background()
	if err := g.r.PushState(ctx, id.String(), tarOf(t, "launch.json", "signed out")); err != nil {
		t.Fatal(err)
	}
	if err := g.r.KeepTaskState(ctx, id.String(), "t1"); !errors.As(err, new(*retirementError)) {
		t.Fatalf("a task whose server does not run: %v", err)
	}
	copies := map[string]string{}
	for _, task := range []string{"t1", "t2"} {
		c, err := g.call(id, task)
		if err != nil {
			t.Fatal(err)
		}
		copies[task] = c
	}
	h.held = map[string][]byte{copies["t1"]: tarOf(t, "state/launch.json", "signed in")}
	if err := g.r.KeepTaskState(ctx, id.String(), "t1"); err != nil {
		t.Fatal(err)
	}
	for _, task := range []string{"t1", "t2"} {
		if again, err := g.call(id, task); err != nil || again != copies[task] || bodyOf(t, h.restored[again], "launch.json") != "signed out" {
			t.Errorf("%s lost the server it ran: %v", task, err)
		}
	}
	c, err := g.call(id, "t3")
	if err != nil {
		t.Fatal(err)
	}
	if bodyOf(t, h.restored[c], "launch.json") != "signed in" {
		t.Error("a later task started without the login that was kept")
	}
	h.peekErr = workload.ErrStateUnsupported
	if err := g.r.KeepTaskState(ctx, id.String(), "t1"); !errors.As(err, new(*domain.Invalid)) || g.kept(id) != "signed in" {
		t.Errorf("a machine too old to give them: %v", err)
	}
}

func TestKeepingATasksFilesNeverCutsACallOrUndoesAPush(t *testing.T) {
	g, h, _, id := newCopiesRig(t, 8)
	ctx := context.Background()
	conflict := func(err error) bool {
		e, ok := errors.AsType[*retirementError](err)
		return ok && e.conflict
	}
	if err := g.r.PushState(ctx, id.String(), tarOf(t, "launch.json", "first")); err != nil {
		t.Fatal(err)
	}
	c, err := g.call(id, "t1")
	if err != nil {
		t.Fatal(err)
	}
	h.held = map[string][]byte{c: tarOf(t, "state/launch.json", "from t1")}

	// A call outside any task runs on the connection's own server.
	a, err := g.admit(id)
	if err != nil {
		t.Fatal(err)
	}
	if err := g.r.KeepTaskState(ctx, id.String(), "t1"); !conflict(err) || g.kept(id) != "first" {
		t.Errorf("while the connection's own server serves a call: %v", err)
	}
	if err := a.Lease.Finish(ctx); err != nil {
		t.Fatal(err)
	}

	if err := g.r.forgetCopyRevisions(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := g.r.KeepTaskState(ctx, id.String(), "t1"); !conflict(err) || g.kept(id) != "first" {
		t.Errorf("a copy that started before the files were replaced: %v", err)
	}
}

func TestReleasingATaskTouchesNoOtherWorkspaceOrTask(t *testing.T) {
	g, h, _, id := newCopiesRig(t, 8)
	for _, task := range []string{"t1", "t2"} {
		if _, err := g.call(id, task); err != nil {
			t.Fatal(err)
		}
	}
	if err := g.r.ReleaseTask(context.Background(), uuid.NewString(), "t1"); err != nil {
		t.Fatal(err)
	}
	if len(h.containers) != 2 {
		t.Fatal("another workspace stopped the task's copy")
	}
	if err := g.r.ReleaseTask(context.Background(), g.ws, "t1"); err != nil {
		t.Fatal(err)
	}
	if len(h.containers) != 1 {
		t.Errorf("%d containers left, want the other task's", len(h.containers))
	}
}

func TestCopiesGoWithTheirConnection(t *testing.T) {
	g, h, _, id := newCopiesRig(t, 8)
	if _, err := g.call(id, "t1"); err != nil {
		t.Fatal(err)
	}
	if _, err := g.call(id, ""); err != nil {
		t.Fatal(err)
	}
	if len(h.containers) != 2 {
		t.Fatalf("%d containers: a call outside a task has the connection's own", len(h.containers))
	}
	h.containers[id.String()] = workload.Spec{InstanceID: id.String()} // its own keeps files; not this test's
	if err := g.r.Retire(context.Background(), id.String()); err != nil {
		t.Fatal(err)
	}
	if len(h.containers) != 0 {
		t.Errorf("%d containers outlived the change of their connection", len(h.containers))
	}
	if _, err := g.call(id, "t2"); err != nil {
		t.Fatal(err)
	}
	g.exec(`DELETE FROM connections WHERE id = $1`, id)
	var rows int
	g.scan(`SELECT count(*) FROM mcp_runtime_instances WHERE instance_id = $1 OR connection_id = $1`, []any{id}, &rows)
	if rows != 0 {
		t.Errorf("%d runtime rows outlived the connection", rows)
	}
}

func TestAConnectionThatDoesNotAskForCopiesRunsOne(t *testing.T) {
	g, h, _, id := newCopiesRig(t, 8)
	g.exec(`UPDATE mcp_server_instances SET json_spec = '{"image": "ghcr.io/acme/mcp:1"}' WHERE id = $1`, id)
	for _, task := range []string{"t1", "t2"} {
		if c, err := g.call(id, task); err != nil || c != id.String() {
			t.Fatalf("%s: %s %v", task, c, err)
		}
	}
	if len(h.containers) != 1 {
		t.Errorf("%d containers, want 1", len(h.containers))
	}
}

func TestReplacedFilesStopTheCopiesThatStartedWithTheOldOnes(t *testing.T) {
	g, h, _, id := newCopiesRig(t, 8)
	ctx := context.Background()
	if err := g.r.PushState(ctx, id.String(), tarOf(t, "launch.json", "leaked")); err != nil {
		t.Fatal(err)
	}
	c, err := g.call(id, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if err := g.r.PushState(ctx, id.String(), tarOf(t, "launch.json", "new")); err != nil {
		t.Fatal(err)
	}
	if len(h.containers) != 0 {
		t.Fatal("a copy goes on with the files that were replaced")
	}
	if _, err := g.call(id, "t1"); err != nil {
		t.Fatal(err)
	}
	if bodyOf(t, h.restored[c], "launch.json") != "new" {
		t.Error("the task's next copy did not start with the new files")
	}
}

func TestFilesAreNotReplacedWhileACopyServesACall(t *testing.T) {
	g, h, _, id := newCopiesRig(t, 8)
	ctx := context.Background()
	if err := g.r.PushState(ctx, id.String(), tarOf(t, "launch.json", "old")); err != nil {
		t.Fatal(err)
	}
	target, err := g.r.Load(ctx, id.String(), "t1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.r.Admit(ctx, target, uuid.NewString(), &gateway.ColdStart{}); err != nil {
		t.Fatal(err)
	}
	var refused *service.RuntimeRetirementError
	if err := g.r.PushState(ctx, id.String(), tarOf(t, "launch.json", "new")); !errors.As(err, &refused) || !refused.Conflict {
		t.Fatalf("err = %v, want a conflict", err)
	}
	if len(h.containers) != 1 || g.kept(id) != "old" {
		t.Error("a refused replacement acted")
	}
}

// startsDuringSave starts a copy while the files are being replaced.
type startsDuringSave struct {
	*memState
	start func()
}

func (s *startsDuringSave) Save(ctx context.Context, ws, id string, files []byte) error {
	if s.start != nil {
		s.start()
	}
	return s.memState.Save(ctx, ws, id, files)
}

func TestACopyThatStartedAsItsFilesWereReplacedIsReplacedOnItsNextCall(t *testing.T) {
	g, h, kept, id := newCopiesRig(t, 8)
	ctx := context.Background()
	if err := g.r.PushState(ctx, id.String(), tarOf(t, "launch.json", "leaked")); err != nil {
		t.Fatal(err)
	}
	target, err := g.r.Load(ctx, id.String(), "t1")
	if err != nil {
		t.Fatal(err)
	}
	var serving gateway.Admission
	g.r.d.State = &startsDuringSave{memState: kept, start: func() {
		if serving, err = g.r.Admit(ctx, target, uuid.NewString(), &gateway.ColdStart{}); err != nil {
			t.Error(err)
		}
	}}
	if err := g.r.PushState(ctx, id.String(), tarOf(t, "launch.json", "new")); err != nil {
		t.Fatalf("the files were replaced, and the push reported %v", err)
	}
	g.r.d.State = kept
	if err := serving.Lease.Finish(ctx); err != nil {
		t.Fatal(err)
	}
	if bodyOf(t, h.restored[target.InstanceID], "launch.json") != "leaked" {
		t.Fatal("the copy did not start with the old files")
	}
	if _, err := g.call(id, "t1"); err != nil {
		t.Fatal(err)
	}
	if bodyOf(t, h.restored[target.InstanceID], "launch.json") != "new" {
		t.Error("the copy goes on with the files that were replaced")
	}
}

func TestLookingAtATasksServerStartsNone(t *testing.T) {
	g, h, _, id := newCopiesRig(t, 8)
	ctx := context.Background()
	runs := func(task string) bool {
		t.Helper()
		ok, err := g.r.TaskRuns(ctx, id.String(), task)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if runs("t1") || len(h.containers) != 0 {
		t.Fatal("a look started a server")
	}
	if _, err := g.call(id, "t1"); err != nil {
		t.Fatal(err)
	}
	if !runs("t1") || runs("t2") {
		t.Fatal("the task whose server runs is told apart from no other")
	}
	if err := g.r.ReleaseTask(ctx, g.ws, "t1"); err != nil {
		t.Fatal(err)
	}
	if runs("t1") {
		t.Fatal("a stopped copy is said to run")
	}
}
