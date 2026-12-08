package workflows

import (
	"strings"
	"sync"
	"testing"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
)

// usageLimited refuses the first model call with a usage limit that lifts at resetsAt.
func usageLimited(resetsAt time.Time, after ...LLMCallResult) llmScript {
	var mu sync.Mutex
	refused := false
	next := turns(after...)
	return func(req LLMCallRequest, attempt int32) (LLMCallResult, error) {
		mu.Lock()
		first := !refused
		refused = true
		mu.Unlock()
		if first {
			return LLMCallResult{}, temporal.NewNonRetryableApplicationError(
				"LLM call failed: Provider returned HTTP 429: The usage limit has been reached", "LLMProviderHTTPError", nil,
				map[string]any{"llm_failure": map[string]any{
					"cause": "usage_limit", "message": "The model provider account's usage limit is reached until it resets.",
					"error_type": "UsageLimitReached", "retryable": false, "resets_at": resetsAt.Unix(),
				}})
		}
		return next(req, attempt)
	}
}

func usageLimitRun(t *testing.T, wait time.Duration, deadline time.Duration) (*fakeRun, *testsuite.TestWorkflowEnvironment, time.Time, time.Time) {
	t.Helper()
	f := newFakeRun()
	f.cfg.OutageWait = api.OutageWait{RetryWindow: time.Minute, Backoff: []time.Duration{time.Minute}, Deadline: deadline}
	env := newEnv(t, f)
	start := env.Now()
	resetsAt := start.Add(wait).Truncate(time.Second).Add(time.Second)
	f.llm[parentTask] = usageLimited(resetsAt, text("The answer is 42."))
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))
	if !env.IsWorkflowCompleted() {
		t.Fatal("workflow did not complete")
	}
	return f, env, start, resetsAt
}

func TestARunWaitsOutAUsageLimitUntilItResetsAndGoesOn(t *testing.T) {
	f, env, _, resetsAt := usageLimitRun(t, 3*time.Hour, 24*time.Hour)
	if err := env.GetWorkflowError(); err != nil {
		t.Fatalf("workflow failed: %v", err)
	}
	if env.Now().Before(resetsAt) {
		t.Fatalf("the run went on at %v, before the limit reset at %v", env.Now(), resetsAt)
	}
	contains(t, f.events(parentTask), domain.EventTaskAwaitingInfra, domain.EventTaskInfraRecovered, domain.EventTaskCompleted)
	awaiting := f.eventData(parentTask, domain.EventTaskAwaitingInfra)
	if awaiting[0]["resume_at"] != resetsAt.UTC().Format(time.RFC3339) {
		t.Fatalf("awaiting = %+v", awaiting[0])
	}
	if msg, _ := awaiting[0]["message"].(string); !strings.Contains(msg, "usage limit") || !strings.Contains(msg, resetsAt.UTC().Format(time.RFC3339)) {
		t.Fatalf("message = %q", msg)
	}
	contains(t, statusesOf(f, parentTask), StatusWaitingForInfra, "running", StatusCompleted)
	for _, e := range f.events(parentTask) {
		if e == domain.EventLLMFailed {
			t.Fatal("a call the run waited out must not be reported failed")
		}
	}
}

func TestAUsageLimitThatResetsPastTheRunsDeadlineFailsTheRun(t *testing.T) {
	f, env, start, _ := usageLimitRun(t, 3*time.Hour, time.Hour)
	if env.GetWorkflowError() == nil {
		t.Fatal("the run must fail when the limit resets past its deadline")
	}
	if waited := env.Now().Sub(start); waited > time.Minute {
		t.Fatalf("the run waited %v for a limit it could not outlast", waited)
	}
	contains(t, f.events(parentTask), domain.EventLLMFailed)
	for _, e := range f.events(parentTask) {
		if e == domain.EventTaskAwaitingInfra {
			t.Fatal("a run that cannot outlast the limit must not wait for it")
		}
	}
}
