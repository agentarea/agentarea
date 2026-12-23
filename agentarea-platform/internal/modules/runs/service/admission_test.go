package service

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/store"
)

const limitDetail = "Одновременно может выполняться не больше 2 задач"

// atMost admits a task while fewer than max run in its workspace.
type atMost struct {
	max  int
	seen []int
}

func (a *atMost) Admit(ctx context.Context, workspaceID string, running func(context.Context, []string) (int, error)) error {
	n, err := running(ctx, []string{workspaceID})
	if err != nil {
		return err
	}
	a.seen = append(a.seen, n)
	if n >= a.max {
		return &api.TaskRefusal{Code: "parallel_tasks_limit", Detail: limitDetail}
	}
	return nil
}

func setTaskStatus(t *testing.T, d db.Database, workspaceID, taskID, status string) {
	t.Helper()
	ws, _ := scope.NewWorkspace(workspaceID, "")
	if err := d.Write(context.Background(), ws, func(ctx context.Context, tx db.Session) error {
		_, err := store.SetSurfaceTaskStatus(ctx, tx, taskID, status, "", time.Now())
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestAnAdmissionRefusalAnswers429AndStoresNoTask(t *testing.T) {
	s, p, _, l, _, ctx := createSurface(t)
	gate := &atMost{max: 2}
	s.d.Admission = gate

	first, err := s.Create(ctx, CreateRequest{AgentID: p.AgentID, Description: "go"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Create(ctx, CreateRequest{AgentID: p.AgentID, Description: "again"})
	var r *Refusal
	if !errors.As(err, &r) || r.Status != http.StatusTooManyRequests || r.Code != "parallel_tasks_limit" || r.Detail != limitDetail ||
		!errors.Is(err, api.ErrTaskRefused) {
		t.Fatalf("over the limit: %v", err)
	}
	if he := r.HTTP(); he.Status != http.StatusTooManyRequests || he.Code != "parallel_tasks_limit" || he.Detail != limitDetail {
		t.Fatalf("answer %+v", he)
	}
	if n := count(t, s.d.DB, p, `SELECT count(*) FROM tasks WHERE workspace_id = $1`, p.WorkspaceID); n != 2 || len(l.launched) != 1 {
		t.Fatalf("tasks %d launched %d: a refused task was stored", n, len(l.launched))
	}

	setTaskStatus(t, s.d.DB, p.WorkspaceID, first.Task.ID, "waiting_for_input")
	if _, err := s.Create(ctx, CreateRequest{AgentID: p.AgentID, Description: "while it waits"}); err != nil {
		t.Fatalf("a task waiting on a person still counted: %v", err)
	}
	if len(gate.seen) != 3 || gate.seen[0] != 1 || gate.seen[1] != 2 || gate.seen[2] != 1 {
		t.Fatalf("counted %v", gate.seen)
	}
}

func TestSubmitCarriesTheRefusalToTheTrigger(t *testing.T) {
	s, p, _, _, _, ctx := createSurface(t)
	s.d.Admission = &atMost{max: 1}
	ws, _ := scope.NewWorkspace(p.WorkspaceID, "")
	_, err := s.Submit(ctx, ws, api.TaskRequest{AgentID: p.AgentID, Description: "hi", UserID: p.UserID})
	if !errors.Is(err, api.ErrTaskRefused) || err.Error() != limitDetail {
		t.Fatalf("submit: %v", err)
	}
}

func TestAFollowUpCannotReopenAFinishedTaskOverTheLimit(t *testing.T) {
	s, p, _, l, _, ctx := createSurface(t)
	got, err := s.Create(ctx, CreateRequest{AgentID: p.AgentID, Description: "go"})
	if err != nil {
		t.Fatal(err)
	}
	setTaskStatus(t, s.d.DB, p.WorkspaceID, got.Task.ID, "failed")
	s.d.Admission = &atMost{max: 1}
	_, err = s.Retry(ctx, p.AgentID, got.Task.ID)
	var he *httpx.Error
	if !errors.As(err, &he) || he.Status != http.StatusTooManyRequests || he.Code != "parallel_tasks_limit" || he.Detail != limitDetail {
		t.Fatalf("retry over the limit: %v", err)
	}
	if len(l.resumed) != 0 {
		t.Fatal("a refused retry resumed the run")
	}
	if n := count(t, s.d.DB, p, `SELECT count(*) FROM tasks WHERE status = 'failed' AND id = $1`, got.Task.ID); n != 1 {
		t.Fatal("a refused retry changed the task")
	}
}

func TestADelegationOverTheLimitIsReportedToTheParent(t *testing.T) {
	d := openDB(t)
	p, parent := seed(t, d)
	child := uuid.NewString()
	s := New(Deps{DB: d, Graph: everyInvoke{}, Pricing: eurPricing{}, Policies: fakePolicies{}, Log: quiet(), Audit: &fakeAudit{},
		Agents: fakeAgents{child: {Name: "helper", ModelID: "m1"}}, Admission: &atMost{max: 2}})
	created, err := s.CreateDelegationTask(context.Background(), p, DelegationInput{ParentTaskID: parent, TargetAgentID: child,
		TargetAgentName: "helper", RunBudget: dec("1")})
	if err != nil || created.Status != "created" {
		t.Fatalf("first child %+v %v", created, err)
	}
	out, err := s.CreateDelegationTask(context.Background(), p, DelegationInput{ParentTaskID: parent, TargetAgentID: child,
		TargetAgentName: "helper", RunBudget: dec("1")})
	if err != nil || out.Status != "failed" || out.Error != limitDetail || !out.NoRoom {
		t.Fatalf("second child %+v %v", out, err)
	}
	if n := count(t, d, p, `SELECT count(*) FROM tasks WHERE parent_task_id = $1`, parent); n != 1 {
		t.Fatalf("children stored %d", n)
	}

	setTaskStatus(t, d, p.WorkspaceID, created.TaskID, "completed")
	setTaskStatus(t, d, p.WorkspaceID, parent, "running")
	s.d.Admission = &atMost{max: 1}
	cont, err := s.ContinueDelegationTask(context.Background(), p, ContinueInput{ParentTaskID: parent, ChildTaskID: created.TaskID,
		TargetAgentID: child, TargetAgentName: "helper", RunBudget: dec("1")})
	if err != nil || cont.Status != "failed" || cont.Error != limitDetail {
		t.Fatalf("continued child %+v %v", cont, err)
	}
	if n := count(t, d, p, `SELECT count(*) FROM tasks WHERE id = $1 AND status = 'completed'`, created.TaskID); n != 1 {
		t.Fatal("a refused continuation reopened the child")
	}
}
