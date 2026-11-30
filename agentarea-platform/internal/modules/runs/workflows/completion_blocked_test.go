package workflows

import (
	"testing"
	"time"

	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/workflow"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
)

const noCredits = "Your plan has no credits left, top up to continue"

func blockedCompletion(id string) ToolCall {
	return ToolCall{ID: id, Name: domain.ToolCompletion, Arguments: `{"result": "` + noCredits + `", "outcome": "blocked"}`}
}

// runBlockedChat completes the first turn blocked, then sends the owner's next message.
func runBlockedChat(t *testing.T, req AgentRunRequest, recordedBeforeTheChange bool) (*fakeRun, *testsuite.TestWorkflowEnvironment) {
	t.Helper()
	f := newFakeRun()
	f.llm[parentTask] = turns(calls(blockedCompletion("c1")), calls(complete("c2", "second answer")))
	env := newEnv(t, f)
	if recordedBeforeTheChange {
		env.OnGetVersion("completion-blocked-in-chat", workflow.DefaultVersion, 1).Return(workflow.DefaultVersion)
	}
	env.RegisterDelayedCallback(func() {
		env.SignalWorkflow(api.SignalWorkflowCommand, api.WorkflowCommandSignal{Command: api.CommandQueueMessage, Payload: map[string]any{"message": "topped up"}})
	}, 10*time.Minute)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)
	return f, env
}

func TestABlockedOutcomeInAChatEndsTheTurnAndTakesTheNextMessage(t *testing.T) {
	f, env := runBlockedChat(t, sessionRequest(), false)

	if res := result(t, env); !res.Success || res.Status != StatusCompleted || res.FinalResponse != "second answer" {
		t.Fatalf("result = %+v", res)
	}
	if f.llmCalls[parentTask] != 2 {
		t.Fatalf("model called %d times", f.llmCalls[parentTask])
	}
	if failed := f.eventData(parentTask, domain.EventTaskFailed); len(failed) != 0 {
		t.Fatalf("task.failed = %+v", failed)
	}
	waits := f.eventData(parentTask, domain.EventTaskAwaitingFollowUp)
	if len(waits) != 2 || waits[0]["final_response"] != noCredits || waits[0]["blocked_reason"] != noCredits {
		t.Fatalf("task.awaiting_follow_up = %+v", waits)
	}
	if _, has := waits[1]["blocked_reason"]; has {
		t.Fatalf("the answered turn carries a blocked reason: %+v", waits[1])
	}
	done := f.eventData(parentTask, domain.EventTaskCompleted)
	if len(done) != 2 || done[0]["result"] != noCredits || done[0]["blocked_reason"] != noCredits {
		t.Fatalf("task.completed = %+v", done)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, st := range f.statuses[parentTask] {
		if st.Status == StatusBlocked || st.FailureReason != "" {
			t.Fatalf("a status counted as a failure: %+v", st)
		}
	}
}

func TestABlockedOutcomeWithoutAFollowUpWindowBlocksTheTask(t *testing.T) {
	f := newFakeRun()
	f.llm[parentTask] = turns(calls(blockedCompletion("c1")))
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))

	assertBlocked(t, f, env)
}

// A history recorded before a chat turn could end blocked replays the blocked task.
func TestABlockedChatRecordedBeforeTheChangeStaysBlocked(t *testing.T) {
	f, env := runBlockedChat(t, sessionRequest(), true)

	assertBlocked(t, f, env)
}

func assertBlocked(t *testing.T, f *fakeRun, env *testsuite.TestWorkflowEnvironment) {
	t.Helper()
	if res := result(t, env); res.Success || res.Status != StatusBlocked || res.FailureReason != "unmet_prerequisite" {
		t.Fatalf("result = %+v", res)
	}
	if f.llmCalls[parentTask] != 1 {
		t.Fatalf("model called %d times", f.llmCalls[parentTask])
	}
	failed := f.eventData(parentTask, domain.EventTaskFailed)
	if len(failed) != 1 || failed[0]["blocked_reason"] != noCredits || failed[0]["failure_reason"] != "unmet_prerequisite" {
		t.Fatalf("task.failed = %+v", failed)
	}
	if waits := f.eventData(parentTask, domain.EventTaskAwaitingFollowUp); len(waits) != 0 {
		t.Fatalf("task.awaiting_follow_up = %+v", waits)
	}
	if st := f.lastStatus(parentTask); st.Status != StatusBlocked || st.Resume != nil {
		t.Fatalf("final status = %+v", st)
	}
}
