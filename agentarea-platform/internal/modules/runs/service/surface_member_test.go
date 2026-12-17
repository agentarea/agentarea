package service

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/durable"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/events"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/store"
)

// cancelLog records the workflows asked to cancel; gone answers not found for those ids, and
// finish ends a run the moment its workflow is asked to cancel.
type cancelLog struct {
	fakeExecutor
	asked  []string
	gone   map[string]bool
	finish func(id string)
}

func (c *cancelLog) Cancel(_ context.Context, id string) error {
	c.asked = append(c.asked, id)
	if c.finish != nil {
		c.finish(id)
	}
	if c.gone[id] {
		return fmt.Errorf("cancel %s: %w", id, durable.ErrNotFound)
	}
	return nil
}

func TestCancelRunsOfCancelsEveryUnfinishedRunOfTheMemberOnce(t *testing.T) {
	d := openDB(t)
	p, running := seed(t, d)
	ws, _ := scope.NewWorkspace(p.WorkspaceID, "")
	ctx := context.Background()
	ids := map[string]string{"running": running}
	if err := d.Write(ctx, ws, func(ctx context.Context, s db.Session) error {
		for _, r := range []struct{ name, status, exec, by string }{
			{"scheduled", "scheduled", "", p.UserID}, {"pending", "pending", "", p.UserID}, {"waiting", "waiting_for_input", "wf-waiting", p.UserID},
			{"done", "completed", "wf-done", p.UserID}, {"theirs", "running", "wf-theirs", "user-2"},
			{"finishing", "running", "wf-finishing", p.UserID},
		} {
			ids[r.name] = uuid.NewString()
			if err := (store.Runs{}).CreateTask(ctx, s, store.NewTask{ID: ids[r.name], AgentID: p.AgentID, Description: "d", Status: r.status,
				ExecutionID: r.exec, CreatedBy: r.by}, time.Now()); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	removed := time.Now()
	ids["later"] = uuid.NewString()
	if err := d.Write(ctx, ws, func(ctx context.Context, s db.Session) error {
		return store.Runs{}.CreateTask(ctx, s, store.NewTask{ID: ids["later"], AgentID: p.AgentID, Description: "d", Status: "running",
			ExecutionID: "wf-later", CreatedBy: p.UserID}, removed.Add(time.Second))
	}); err != nil {
		t.Fatal(err)
	}
	exec := &cancelLog{gone: map[string]bool{"task-" + ids["pending"]: true}}
	exec.finish = func(id string) {
		if id != "wf-finishing" {
			return
		}
		if err := d.Write(ctx, ws, func(ctx context.Context, s db.Session) error {
			_, err := s.Q().Exec(ctx, `UPDATE tasks SET status = 'completed' WHERE id = $1`, ids["finishing"])
			return err
		}); err != nil {
			t.Error(err)
		}
	}
	s := NewSurface(SurfaceDeps{DB: d, Executor: exec, Log: quiet(), Now: func() time.Time { return removed.Add(time.Hour) }})
	if n, err := s.MemberRuns(ctx, ws, p.UserID); err != nil || n != 6 {
		t.Fatalf("member runs = %d %v", n, err)
	}
	cancel := func() int {
		t.Helper()
		var n int
		if err := d.Write(ctx, ws, func(ctx context.Context, sess db.Session) error {
			var err error
			n, err = s.CancelRunsOf(ctx, sess, p.UserID, removed)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := cancel(); n != 5 {
		t.Fatalf("cancelled %d", n)
	}
	for _, want := range []string{"task-" + ids["running"], "task-" + ids["scheduled"], "task-" + ids["pending"], "wf-waiting"} {
		if !slices.Contains(exec.asked, want) {
			t.Errorf("workflow %s was not cancelled: %v", want, exec.asked)
		}
	}
	statuses, err := func() (map[string]string, error) {
		sess, release, err := d.Read(ctx, ws)
		if err != nil {
			return nil, err
		}
		defer release()
		var all []uuid.UUID
		for _, id := range ids {
			all = append(all, uuid.MustParse(id))
		}
		return store.Runs{}.TaskStatuses(ctx, sess, all)
	}()
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"running": "cancelled", "scheduled": "cancelled", "pending": "cancelled", "waiting": "cancelled",
		"done": "completed", "theirs": "running", "finishing": "completed", "later": "running"} {
		if got := statuses[ids[name]]; got != want {
			t.Errorf("%s: %s, want %s", name, got, want)
		}
	}
	var stamped int
	if err := d.Write(ctx, ws, func(ctx context.Context, sess db.Session) error {
		return sess.Q().QueryRow(ctx, `SELECT count(*) FROM tasks WHERE workspace_id = $1 AND status = 'cancelled' AND completed_at IS NOT NULL`,
			p.WorkspaceID).Scan(&stamped)
	}); err != nil || stamped != 4 {
		t.Fatalf("cancelled runs with completed_at: %d %v", stamped, err)
	}
	asked := len(exec.asked)
	if n := cancel(); n != 0 || len(exec.asked) != asked {
		t.Fatalf("the second cancel did %d runs and asked %v", n, exec.asked[asked:])
	}
	if n, err := s.MemberRuns(ctx, ws, p.UserID); err != nil || n != 1 {
		t.Fatalf("member runs after = %d %v", n, err)
	}
}

// submitLog is a broker that keeps what was submitted to it.
type submitLog struct {
	events.Broker
	streams []string
}

func (b *submitLog) Submit(_ context.Context, stream string, _ map[string]string, _ time.Duration) (string, error) {
	b.streams = append(b.streams, stream)
	return "1-0", nil
}

// closedLog answers each workflow's status from closed: true is a workflow that ended. A
// running one started at started, or long ago.
type closedLog struct {
	cancelLog
	closed  map[string]bool
	started time.Time
}

func (c *closedLog) Status(_ context.Context, id string) (durable.Result, error) {
	if c.closed[id] {
		return durable.Result{WorkflowID: id, Status: durable.StatusTerminated}, nil
	}
	at := c.started
	if at.IsZero() {
		at = time.Now().Add(-time.Hour)
	}
	return durable.Result{WorkflowID: id, Status: durable.StatusRunning, StartTime: &at}, nil
}

func TestStoppingARunWhoseWorkflowIsGoneClosesTheTask(t *testing.T) {
	d := openDB(t)
	p, gone := seed(t, d)
	q, ended := seed(t, d)
	r, live := seed(t, d)
	ctx := context.Background()
	broker := &submitLog{}
	exec := &closedLog{cancelLog: cancelLog{gone: map[string]bool{"task-" + gone: true}}, closed: map[string]bool{"task-" + ended: true}}
	s := NewSurface(SurfaceDeps{DB: d, Executor: exec, Broker: broker, Log: quiet(), Now: time.Now})
	stop := func(pr Principal, id string) (bool, error) {
		t.Helper()
		ws, _ := scope.NewWorkspace(pr.WorkspaceID, "")
		task, _, err := loadTask(ctx, d, ws, id)
		if err != nil {
			t.Fatal(err)
		}
		return s.stopRun(ctx, authn.Caller{Principal: authn.Principal{UserID: pr.UserID}, Workspace: ws}, task)
	}

	for name, c := range map[string]struct {
		p  Principal
		id string
	}{"never started": {p, gone}, "ended without recording it": {q, ended}} {
		if ok, err := stop(c.p, c.id); err != nil || !ok {
			t.Fatalf("%s: not stopped: %v %v", name, ok, err)
		}
		if n := count(t, d, c.p, `SELECT count(*) FROM tasks WHERE id = $1 AND status = 'cancelled'`, c.id); n != 1 {
			t.Fatalf("%s: the task is still open; nothing else will ever record its end", name)
		}
		if n := count(t, d, c.p, `SELECT count(*) FROM task_conversation_entries WHERE task_id = $1 AND name = 'task.cancelled'`, c.id); n != 1 {
			t.Fatalf("%s: %d task.cancelled rows", name, n)
		}
	}
	if !slices.Equal(broker.streams, []string{events.TaskEvents, events.TaskEvents}) {
		t.Fatalf("published to %v", broker.streams)
	}

	if ok, err := stop(r, live); err != nil || !ok {
		t.Fatalf("a live workflow was not asked to cancel: %v %v", ok, err)
	}
	if n := count(t, d, r, `SELECT count(*) FROM tasks WHERE id = $1 AND status = 'running'`, live); n != 1 || len(broker.streams) != 2 {
		t.Fatal("a live run records its own end; nothing is written for it here")
	}
}

func TestASubtaskWhoseParentStillRunsIsLeftToTheParent(t *testing.T) {
	d := openDB(t)
	p, parent := seed(t, d)
	ws, _ := scope.NewWorkspace(p.WorkspaceID, "")
	ctx := context.Background()
	child := uuid.NewString()
	if err := d.Write(ctx, ws, func(ctx context.Context, s db.Session) error {
		if err := (store.Runs{}).CreateTask(ctx, s, store.NewTask{ID: child, AgentID: p.AgentID, Description: "d", Status: "submitted",
			ExecutionID: "delegation-x", CreatedBy: p.UserID, ParentTaskID: parent}, time.Now()); err != nil {
			return err
		}
		_, err := s.Q().Exec(ctx, `UPDATE tasks SET task_metadata = json_build_object('created_via', 'agent_delegation', 'parent_task_id', $2::text) WHERE id = $1`, child, parent)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	exec := &closedLog{cancelLog: cancelLog{gone: map[string]bool{"delegation-x": true}}}
	s := NewSurface(SurfaceDeps{DB: d, Executor: exec, Broker: &submitLog{}, Log: quiet(), Now: time.Now})
	task, _, err := loadTask(ctx, d, ws, child)
	if err != nil {
		t.Fatal(err)
	}
	c := authn.Caller{Principal: authn.Principal{UserID: p.UserID}, Workspace: ws}
	if _, err := s.stopRun(ctx, c, task); err == nil || !strings.Contains(err.Error(), "starts or closes it") {
		t.Fatalf("a subtask its live parent may still start was closed under it: %v", err)
	}
	exec.started = time.Now().Add(time.Minute)
	if ok, err := s.stopRun(ctx, c, task); err != nil || !ok {
		t.Fatalf("a subtask a later run of its parent never delegated stays open: %v %v", ok, err)
	}
}
