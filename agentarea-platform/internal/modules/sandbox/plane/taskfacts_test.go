package plane

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/config"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/events"
)

type shortened struct {
	calls []string
}

func (s *shortened) ShortenLease(_ context.Context, workspaceID, taskID string, ttl time.Duration) error {
	s.calls = append(s.calls, workspaceID+" "+taskID+" "+ttl.String())
	return nil
}

func (s *shortened) ReapExpired(context.Context, time.Time) (int, error) { return 0, nil }

func taskEvent(typ, task string, data map[string]any) events.IntegrationEvent {
	return events.IntegrationEvent{Type: typ, Subject: task, Data: data, Extensions: map[string]string{"workspace": "ws-1"}}
}

func TestTaskFactsShortenTheLeaseOfASandboxNoLongerNeeded(t *testing.T) {
	leases := &shortened{}
	p := &Plane{cfg: Config{FollowUpGrace: 2 * time.Minute}, leases: leases}
	ctx := context.Background()
	for _, e := range []events.IntegrationEvent{
		taskEvent("task.completed", "t-done", nil),
		taskEvent("task.failed", "t-failed", nil),
		taskEvent("task.cancelled", "t-stopped", nil),
		taskEvent("task.awaiting_follow_up", "t-waiting", nil),
		taskEvent("delegation.completed", "t-parent", map[string]any{"child_task_id": "t-child"}),
		taskEvent("tool.result", "t-busy", nil),
		taskEvent("task.completed", "", nil),
	} {
		if err := p.TaskEvent(ctx, e); err != nil {
			t.Fatalf("%s: %v", e.Type, err)
		}
	}
	want := []string{"ws-1 t-done 0s", "ws-1 t-failed 0s", "ws-1 t-stopped 0s", "ws-1 t-waiting 2m0s", "ws-1 t-child 0s"}
	if !slices.Equal(leases.calls, want) {
		t.Fatalf("shortened %q, want %q: an ended task's now, a waiting one's to the follow-up grace, a delivered subtask's now", leases.calls, want)
	}
}

func TestTaskFactsAreIgnoredWithoutAProviderTheManagerLeases(t *testing.T) {
	p := &Plane{}
	if err := p.TaskEvent(context.Background(), taskEvent("task.completed", "t-done", nil)); err != nil {
		t.Fatal(err)
	}
}

func TestTheFollowUpGraceIsConfigured(t *testing.T) {
	cfg := loadTestConfig(t, map[string]string{"AGENTAREA_SANDBOX_FOLLOWUP_GRACE": "3m", "AGENTAREA_SANDBOX_SAVE_GRACE": "7m"})
	if cfg.FollowUpGrace != 3*time.Minute || cfg.Runtime.SaveGrace != 7*time.Minute {
		t.Fatalf("follow-up grace %s, save grace %s", cfg.FollowUpGrace, cfg.Runtime.SaveGrace)
	}
	for name, value := range map[string]string{"AGENTAREA_SANDBOX_SAVE_GRACE": "", "AGENTAREA_SANDBOX_FOLLOWUP_GRACE": "soon"} {
		vars := sandboxEnv(map[string]string{name: value})
		if value == "" {
			delete(vars, name)
		}
		l := config.FromMap(vars)
		LoadConfig(l)
		if err := l.Err(); err == nil || !strings.Contains(err.Error(), name) {
			t.Fatalf("%s=%q: %v, want it refused by name: the lifecycle policy has no defaults", name, value, err)
		}
	}
}
