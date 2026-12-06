package plane

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/config"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/events"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/sandboxruntime"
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
	p := &Plane{cfg: Config{Runtime: sandboxruntime.Config{FollowUpGrace: 2 * time.Minute}}, leases: leases}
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

func e2bEnv(extra map[string]string) map[string]string {
	vars := sandboxEnv(map[string]string{
		"AGENTAREA_SANDBOX_PROVIDER":      "e2b",
		"AGENTAREA_SANDBOX_E2B_URL":       "https://api.e2b.example",
		"AGENTAREA_SANDBOX_E2B_API_KEY":   "e2b_test",
		"AGENTAREA_SANDBOX_E2B_TEMPLATE":  "agentarea-runtime",
		"AGENTAREA_SANDBOX_E2B_ISOLATION": "firecracker",
	})
	for k, v := range extra {
		if v == "" {
			delete(vars, k)
		} else {
			vars[k] = v
		}
	}
	return vars
}

func loadErr(vars map[string]string) error {
	l := config.FromMap(vars)
	LoadConfig(l)
	return l.Err()
}

func TestAnExternalProviderIsGivenItsGraces(t *testing.T) {
	cfg := loadTestConfig(t, e2bEnv(map[string]string{"AGENTAREA_SANDBOX_FOLLOWUP_GRACE": "3m", "AGENTAREA_SANDBOX_SAVE_GRACE": "7m"}))
	if cfg.Runtime.FollowUpGrace != 3*time.Minute || cfg.Runtime.SaveGrace != 7*time.Minute {
		t.Fatalf("follow-up grace %s, save grace %s", cfg.Runtime.FollowUpGrace, cfg.Runtime.SaveGrace)
	}
}

func TestAnExternalProviderRefusesAMissingOrMalformedGrace(t *testing.T) {
	for _, c := range []struct{ name, value, want string }{
		{"AGENTAREA_SANDBOX_SAVE_GRACE", "", config.ErrMissing.Error()},
		{"AGENTAREA_SANDBOX_FOLLOWUP_GRACE", "", config.ErrMissing.Error()},
		{"AGENTAREA_SANDBOX_SAVE_GRACE", "0s", "must be a positive duration"},
		{"AGENTAREA_SANDBOX_FOLLOWUP_GRACE", "soon", "must be a non-negative duration"},
	} {
		err := loadErr(e2bEnv(map[string]string{c.name: c.value}))
		if err == nil || !strings.Contains(err.Error(), c.name+": "+c.want) {
			t.Fatalf("%s=%q: %v, want %q: the lifecycle policy has no defaults", c.name, c.value, err, c.want)
		}
	}
}

func TestABuiltinSandboxNeedsNoGrace(t *testing.T) {
	for _, provider := range []string{"", "kubernetes", "docker"} {
		vars := sandboxEnv(map[string]string{"AGENTAREA_SANDBOX_PROVIDER": provider})
		delete(vars, "AGENTAREA_SANDBOX_SAVE_GRACE")
		delete(vars, "AGENTAREA_SANDBOX_FOLLOWUP_GRACE")
		if err := loadErr(vars); err != nil {
			t.Fatalf("provider %q: %v, want the graces unread: nothing leases a built-in sandbox", provider, err)
		}
	}
}

func TestTheReaperComesRoundWithinTheSaveGrace(t *testing.T) {
	for _, interval := range []string{"0s", "5m", "10m"} {
		err := loadErr(e2bEnv(map[string]string{"AGENTAREA_SANDBOX_TASK_GC_INTERVAL": interval, "AGENTAREA_SANDBOX_SAVE_GRACE": "5m"}))
		if err == nil || !strings.Contains(err.Error(), "AGENTAREA_SANDBOX_TASK_GC_INTERVAL") {
			t.Fatalf("interval %s: %v, want it refused: the provider deletes a sandbox before the reaper saves it", interval, err)
		}
	}
	loadTestConfig(t, e2bEnv(map[string]string{"AGENTAREA_SANDBOX_TASK_GC_INTERVAL": "1m", "AGENTAREA_SANDBOX_SAVE_GRACE": "5m"}))
}
