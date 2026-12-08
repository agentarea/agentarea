package store

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
)

func TestCountRunningCountsTheTasksThatRunInTheGivenWorkspaces(t *testing.T) {
	pool := openPool(t)
	ctx := context.Background()
	a, b, other := workspace(t, pool), workspace(t, pool), workspace(t, pool)
	add := func(s db.Session, status string) {
		t.Helper()
		if err := (Runs{}).CreateTask(ctx, s, NewTask{ID: uuid.NewString(), AgentID: uuid.NewString(), Description: "d", Status: status, CreatedBy: "u"}, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	for _, status := range []string{"pending", "submitted", "running", "waiting_for_input", "waiting_for_approval",
		"waiting_for_continuation", "scheduled", "completed", "failed", "cancelled", "blocked"} {
		add(a, status)
	}
	add(b, "running")
	add(other, "running")

	n, err := CountRunning(ctx, pool, []string{a.Workspace().ID(), b.Workspace().ID()})
	if err != nil || n != 4 {
		t.Fatalf("running %d %v, want 4: pending, submitted and running in one workspace, running in the other", n, err)
	}
	if n, err := CountRunning(ctx, pool, nil); err != nil || n != 0 {
		t.Fatalf("no workspaces counted %d %v", n, err)
	}
}
