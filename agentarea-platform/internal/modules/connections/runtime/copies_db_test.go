package runtime

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/gateway"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/workload"
	dataplanesapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
)

// host is a machine that runs any number of workloads, each on its own.
type host struct {
	*fakeMachine
	containers map[string]workload.Spec
	restored   map[string][]byte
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
		workload.StatePathLabel: s.StatePath, workload.StateRevisionLabel: s.Labels[workload.StateRevisionLabel]}}, nil
}

func (h *host) Delete(_ context.Context, id string) error {
	delete(h.containers, id)
	return nil
}

func (h *host) Restore(_ context.Context, id string, state []byte) error {
	h.restored[id] = state
	return nil
}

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
