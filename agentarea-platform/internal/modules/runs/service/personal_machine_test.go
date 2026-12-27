package service

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/durable"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/store"
)

// The caller may act on the task as anyone may on their own, yet its machine is another
// person's: nothing that has the CLI there go on may come from them.
func TestOnlyTheMachinesOwnerHasItsTurnsGoOn(t *testing.T) {
	d := openDB(t)
	p, _ := seed(t, d)
	ws, err := scope.NewWorkspace(p.WorkspaceID, "")
	if err != nil {
		t.Fatal(err)
	}
	client, running, failed := uuid.NewString(), uuid.NewString(), uuid.NewString()
	task := func(id, status string) store.NewTask {
		return store.NewTask{ID: id, AgentID: p.AgentID, Description: "d", Status: status, CreatedBy: p.UserID,
			ExecutionID: "task-" + id, Metadata: map[string]any{runnerClientKey: client}}
	}
	if err := d.Write(context.Background(), ws, func(ctx context.Context, s db.Session) error {
		return errors.Join(store.Runs{}.CreateTask(ctx, s, task(running, "running"), time.Now()),
			store.Runs{}.CreateTask(ctx, s, task(failed, "failed"), time.Now()))
	}); err != nil {
		t.Fatal(err)
	}
	c := callerIn(t, p.WorkspaceID, p.UserID)
	x := &asksOnce{fakeExecutor{status: durable.Result{Status: durable.StatusRunning}}}
	s := NewSurface(SurfaceDeps{DB: d, Executor: x, Agents: agentFound{}, Log: quiet(), Now: fixedNow,
		Admin:                func(context.Context) error { return nil },
		DirectsClientMachine: func(context.Context, authn.Caller, string) (bool, error) { return false, nil }})
	ctx, runs, text := authn.WithCaller(context.Background(), c), s.PlatformRuns(), "do this"
	for name, act := range map[string]func() error{
		"resume": func() error { _, err := s.Resume(ctx, p.AgentID, running); return err },
		"input": func() error {
			_, err := s.SubmitInput(ctx, p.AgentID, running, InputSubmission{InputRequestID: "i1"})
			return err
		},
		"continue":   func() error { _, err := s.ContinueExecution(ctx, running, Continuation{Iterations: 1}); return err },
		"mcp resume": func() error { _, err := runs.Resume(ctx, c, running); return err },
		"mcp input":  func() error { _, err := runs.SendInput(ctx, c, running, "i1", nil); return err },
		"mcp retry":  func() error { return runs.Retry(ctx, c, failed) },
		"mcp message": func() error {
			_, err := runs.SendCommand(ctx, c, running, api.RunCommand{Command: api.CommandQueueMessage, Message: &text})
			return err
		},
	} {
		var he *httpx.Error
		if err := act(); !errors.As(err, &he) || he.Status != http.StatusForbidden || he.Detail != ownerOnly {
			t.Errorf("%s: %v", name, err)
		}
	}
	if len(x.signals) != 0 {
		t.Fatalf("reached the run: %v", x.signals)
	}
}
