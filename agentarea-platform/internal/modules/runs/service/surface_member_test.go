package service

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/durable"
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
