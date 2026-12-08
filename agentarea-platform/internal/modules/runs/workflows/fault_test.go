package workflows

import (
	"testing"

	"go.temporal.io/sdk/temporal"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
)

func outOfCredits(LLMCallRequest, int32) (LLMCallResult, error) {
	return LLMCallResult{}, temporal.NewNonRetryableApplicationError("402 Payment Required", "LLMProviderHTTPError", nil,
		map[string]any{"llm_failure": map[string]any{"cause": "provider_out_of_credits", "message": "out of credits", "error_type": "ProviderQuotaExceeded", "retryable": false}})
}

func failedFault(t *testing.T, f *fakeRun) any {
	t.Helper()
	failed := f.eventData(parentTask, domain.EventTaskFailed)
	if len(failed) != 1 {
		t.Fatalf("task.failed = %+v, events %v", failed, f.events(parentTask))
	}
	if st := f.lastStatus(parentTask); st.Fault != failed[0]["fault"] {
		t.Fatalf("the task row's fault %q differs from the event's %v", st.Fault, failed[0]["fault"])
	}
	return failed[0]["fault"]
}

// The platform's own provider account running dry is the platform's failure, not the workspace's.
func TestAPlatformProviderOutOfCreditsIsThePlatformsFault(t *testing.T) {
	f := newFakeRun()
	f.cfg.Model.ManagedBy = "platform"
	f.llm[parentTask] = outOfCredits
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))

	if got := failedFault(t, f); got != FaultPlatform {
		t.Fatalf("fault = %v", got)
	}
}

// The workspace's own provider key running dry is the workspace's to fix.
func TestTheWorkspacesProviderOutOfCreditsIsTheWorkspacesFault(t *testing.T) {
	f := newFakeRun()
	f.llm[parentTask] = outOfCredits
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))

	if got := failedFault(t, f); got != FaultWorkspace {
		t.Fatalf("fault = %v", got)
	}
}

// A policy limit is the workspace's setting; an agent going round in circles is the agent's.
func TestALimitIsTheWorkspacesFaultAndALoopTheAgents(t *testing.T) {
	f := newFakeRun()
	f.llm[parentTask] = turns(calls(search("a")), calls(search("b")), calls(search("c")))
	env := newEnv(t, f)
	req := request(map[string]any{"session": map[string]any{"continue": false}, "interaction": map[string]any{"channel": "none"}})
	req.Policy.Execution.MaxModelTurns = intp(2)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)
	if res := result(t, env); res.FailureReason != ReasonIteration {
		t.Fatalf("result = %+v", res)
	}
	if got := failedFault(t, f); got != FaultWorkspace {
		t.Fatalf("limit fault = %v", got)
	}

	f = newFakeRun()
	f.llm[parentTask] = turns(sameSearch("s1"), sameSearch("s2"), sameSearch("s3"), sameSearch("s4"))
	env = newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))
	if res := result(t, env); res.FailureReason != ReasonLoop {
		t.Fatalf("result = %+v", res)
	}
	if got := failedFault(t, f); got != FaultAgent {
		t.Fatalf("loop fault = %v", got)
	}
}
