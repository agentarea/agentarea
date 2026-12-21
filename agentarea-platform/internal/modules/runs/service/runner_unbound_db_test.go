package service

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/durable"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/store"
)

type unboundSignal struct {
	workflowID, signal string
	arg                any
}

type recordingExecutor struct {
	durable.Executor
	sent []unboundSignal
	gone string
}

func (x *recordingExecutor) Signal(_ context.Context, workflowID, signal string, args ...any) error {
	if workflowID == x.gone {
		return durable.ErrNotFound
	}
	x.sent = append(x.sent, unboundSignal{workflowID, signal, args[0]})
	return nil
}

func TestStoppingAClientsTurnsSignalsItsUnfinishedTasksOnly(t *testing.T) {
	d := openDB(t)
	ctx := context.Background()
	wsID := uuid.NewString()
	ws, err := scope.NewWorkspace(wsID, "")
	if err != nil {
		t.Fatal(err)
	}
	client, other := uuid.NewString(), uuid.NewString()
	tasks := map[string]struct {
		status, client string
	}{
		"running":  {"running", client},
		"approval": {"waiting_for_approval", client},
		"closed":   {"running", client},
		"done":     {"completed", client},
		"failed":   {"failed", client},
		"other":    {"running", other},
		"platform": {"running", ""},
	}
	exec := map[string]string{}
	if err := d.Write(ctx, ws, func(ctx context.Context, s db.Session) error {
		if _, err := s.Q().Exec(ctx, `INSERT INTO workspaces (id, name, owner_user_id, slug) VALUES ($1, 'W', 'owner', $2)`, wsID, "ws-"+wsID[:8]); err != nil {
			return err
		}
		for name, tk := range tasks {
			id := uuid.NewString()
			exec[name] = "task-" + id
			meta := map[string]any{}
			if tk.client != "" {
				meta["runner_client_id"] = tk.client
			}
			if err := (store.Runs{}).CreateTask(ctx, s, store.NewTask{ID: id, AgentID: uuid.NewString(), Description: name, Status: tk.status,
				ExecutionID: exec[name], Metadata: meta, CreatedBy: "user-1"}, time.Now()); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	x := &recordingExecutor{gone: exec["closed"]}
	s := NewSurface(SurfaceDeps{DB: d, Executor: x, Log: quiet(), Now: fixedNow})
	if err := s.StopClientTurns(ctx, ws, client, "The machine was revoked."); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, sig := range x.sent {
		if sig.signal != api.SignalRunnerUnbound || sig.arg != (api.RunnerUnboundSignal{Reason: "The machine was revoked."}) {
			t.Fatalf("sent %+v", sig)
		}
		got = append(got, sig.workflowID)
	}
	slices.Sort(got)
	want := []string{exec["approval"], exec["running"]}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("unboundSignal %v, want the client's unfinished runs %v", got, want)
	}
}
