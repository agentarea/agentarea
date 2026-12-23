package workflows

import (
	"strings"
	"sync"
	"testing"
	"time"

	"go.temporal.io/sdk/temporal"

	modelsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/models/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
)

// refusedFirst refuses the first n model calls for cause, then answers.
func refusedFirst(n int, cause string, retryable bool, after ...LLMCallResult) llmScript {
	var mu sync.Mutex
	next := turns(after...)
	return func(req LLMCallRequest, attempt int32) (LLMCallResult, error) {
		mu.Lock()
		refuse := n > 0
		n--
		mu.Unlock()
		if !refuse {
			return next(req, attempt)
		}
		detail := map[string]any{"llm_failure": map[string]any{"cause": cause, "message": "The provider said no.", "error_type": "X", "retryable": retryable}}
		if retryable {
			return LLMCallResult{}, temporal.NewApplicationError("LLM call failed: raw provider words", "LLMProviderHTTPError", detail)
		}
		return LLMCallResult{}, temporal.NewNonRetryableApplicationError("LLM call failed: raw provider words", "LLMProviderHTTPError", nil, detail)
	}
}

func modelOutageRun(t *testing.T, script llmScript, managedBy string) (*fakeRun, time.Duration, error) {
	t.Helper()
	f := newFakeRun()
	f.cfg.Model.ManagedBy = managedBy
	f.cfg.OutageWait = api.OutageWait{RetryWindow: time.Minute, Backoff: []time.Duration{10 * time.Minute}, Deadline: 2 * time.Hour}
	env := newEnv(t, f)
	start := env.Now()
	f.llm[parentTask] = script
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))
	if !env.IsWorkflowCompleted() {
		t.Fatal("workflow did not complete")
	}
	return f, env.Now().Sub(start), env.GetWorkflowError()
}

func TestARunWaitsUntilThePlatformsAccountIsToppedUp(t *testing.T) {
	f, waited, err := modelOutageRun(t, refusedFirst(2, "provider_out_of_credits", false, text("The answer is 42.")), modelsapi.ManagedByPlatform)
	if err != nil {
		t.Fatalf("workflow failed: %v", err)
	}
	if waited < 20*time.Minute {
		t.Fatalf("the run went on after %v", waited)
	}
	contains(t, f.events(parentTask), domain.EventTaskAwaitingInfra, domain.EventTaskInfraRecovered, domain.EventTaskCompleted)
	msg, _ := f.eventData(parentTask, domain.EventTaskAwaitingInfra)[0]["message"].(string)
	if !strings.Contains(msg, "The provider said no.") || strings.Contains(msg, "raw provider words") {
		t.Fatalf("message = %q", msg)
	}
}

func TestARunOnTheWorkspacesOwnAccountOutOfCreditsStopsAtOnce(t *testing.T) {
	f, waited, _ := modelOutageRun(t, refusedFirst(1, "provider_out_of_credits", false, text("unused")), "")
	if waited > time.Minute {
		t.Fatalf("the run waited %v for its owner's account", waited)
	}
	for _, e := range f.events(parentTask) {
		if e == domain.EventTaskAwaitingInfra {
			t.Fatal("only the owner can top up their account; the run must not wait")
		}
	}
	contains(t, statusesOf(f, parentTask), StatusBlocked)
}

func TestARunWaitsOutAProviderThatIsDown(t *testing.T) {
	attempts := int(modelCall().MaxAttempts)
	f, waited, err := modelOutageRun(t, refusedFirst(attempts, "provider_unavailable", true, text("The answer is 42.")), "")
	if err != nil {
		t.Fatalf("workflow failed: %v", err)
	}
	if waited < 10*time.Minute {
		t.Fatalf("the run went on after %v", waited)
	}
	contains(t, f.events(parentTask), domain.EventTaskAwaitingInfra, domain.EventTaskInfraRecovered, domain.EventTaskCompleted)
}
