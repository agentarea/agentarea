package workflows

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
)

// acceptedRun is a saved task whose acceptance check runs agent-9, with repairs left.
func acceptedRun(repairs int, checker ...LLMCallResult) (*fakeRun, AgentRunRequest) {
	f := newFakeRun()
	f.llm[childTask] = turns(checker...)
	req := request(nil)
	req.WorkflowMetadata = map[string]any{acceptanceKey: map[string]any{"agent_id": "agent-9", "repairs": float64(repairs)}}
	return f, req
}

func TestAnAcceptedResultCompletesTheTaskAndTheCheckerChangesNoFiles(t *testing.T) {
	f, req := acceptedRun(2, text(`Looks right. {"pass": true, "notes": ""}`))
	f.llm[parentTask] = turns(calls(complete("c1", "The answer is 42.")))
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)

	res := result(t, env)
	if !res.Success || res.Status != StatusCompleted || res.FinalResponse != "The answer is 42." {
		t.Fatalf("result = %+v", res)
	}
	if len(f.created) != 1 || f.created[0].TargetAgentID != "agent-9" || !f.created[0].OwnFiles || !f.created[0].Acceptance {
		t.Fatalf("created = %+v", f.created)
	}
	if !strings.Contains(f.created[0].Message, "Find the answer") || !strings.Contains(f.created[0].Message, "The answer is 42.") {
		t.Fatalf("the checker was not told the task and the result: %q", f.created[0].Message)
	}
	if len(f.handedOver) != 1 || len(f.delivered) != 0 {
		t.Fatalf("handed over %+v, delivered %+v: the checker reads a copy and delivers nothing", f.handedOver, f.delivered)
	}
}

func TestARejectedResultGoesBackToTheExecutorWithTheNotes(t *testing.T) {
	f, req := acceptedRun(2, text(`{"pass": false, "notes": "The total is missing VAT."}`), text(`{"pass": true, "notes": ""}`))
	f.llm[parentTask] = turns(calls(complete("c1", "Total 100.")), calls(complete("c2", "Total 120 with VAT.")))
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)

	res := result(t, env)
	if !res.Success || res.FinalResponse != "Total 120 with VAT." {
		t.Fatalf("result = %+v", res)
	}
	rows, err := json.Marshal(f.rows[parentTask])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rows), `acceptance_failed`) || !strings.Contains(string(rows), "The total is missing VAT.") {
		t.Fatalf("the executor's conversation lacks the checker's notes: %s", rows)
	}
	if len(f.created) != 2 {
		t.Fatalf("checks = %d", len(f.created))
	}
}

func TestAResultStillRejectedAfterItsRepairsGoesToAPerson(t *testing.T) {
	f, req := acceptedRun(0, text(`{"pass": false, "notes": "Wrong client."}`))
	f.llm[parentTask] = turns(calls(complete("c1", "Sent to ACME.")))
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)

	res := result(t, env)
	if res.Success || res.Status != StatusBlocked || res.FailureReason != "acceptance_failed" || !strings.Contains(res.ErrorMessage, "Wrong client.") {
		t.Fatalf("result = %+v", res)
	}
}

func TestACheckerWithoutAVerdictGoesToAPersonNotThrough(t *testing.T) {
	f, req := acceptedRun(2, text("I think it is fine."))
	f.llm[parentTask] = turns(calls(complete("c1", "Done.")))
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)

	res := result(t, env)
	if res.Success || res.Status != StatusBlocked || res.FailureReason != "acceptance_unavailable" {
		t.Fatalf("result = %+v", res)
	}
}

func TestARunRecordedBeforeTheCheckCompletesWithoutIt(t *testing.T) {
	f, req := acceptedRun(2, text(`{"pass": false, "notes": "no"}`))
	f.llm[parentTask] = turns(calls(complete("c1", "Done.")))
	env := newEnv(t, f)
	env.OnGetVersion(versionAcceptanceCheck, workflow.DefaultVersion, 1).Return(workflow.DefaultVersion)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)

	if res := result(t, env); !res.Success || len(f.created) != 0 {
		t.Fatalf("result = %+v, created = %+v", res, f.created)
	}
}

func TestVerdictIsTheJSONObjectInTheCheckersReply(t *testing.T) {
	for reply, want := range map[string]*verdict{
		`{"pass": true, "notes": ""}`:                                 {Pass: true},
		"Checked.\n```json\n{\"pass\": false, \"notes\": \"x\"}\n```": {Notes: "x"},
		`I looked {at it}. {"pass": false, "notes": "y"}`:             {Notes: "y"},
		`{"notes": "no pass key"}`:                                    nil,
		"fine":                                                        nil,
	} {
		got, ok := parseVerdict(reply)
		if want == nil {
			if ok {
				t.Fatalf("%q: verdict %+v", reply, got)
			}
			continue
		}
		if !ok || got != *want {
			t.Fatalf("%q: verdict %+v, %v", reply, got, ok)
		}
	}
}

func TestTheExecutorIsToldOfTheCheckBeforeItStartsAndTheNotesAreTheCheckers(t *testing.T) {
	f, req := acceptedRun(1, text(`{"pass": false, "notes": "No VAT."}`), text(`{"pass": true}`))
	f.llm[parentTask] = turns(calls(complete("c1", "100")), calls(complete("c2", "120")))
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)

	result(t, env)
	var system, user int
	for _, row := range f.rows[parentTask] {
		b, err := json.Marshal(row)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "acceptance check") && strings.Contains(string(b), `"system"`) {
			system++
		}
		if strings.Contains(string(b), "No VAT.") && strings.Contains(string(b), `"role":"user"`) {
			user++
		}
	}
	if system == 0 {
		t.Fatal("the system prompt does not say the task has a check")
	}
	if user != 0 {
		t.Fatal("the checking agent's words were passed off as a message of the platform or the user")
	}
}

func TestACheckWhoseRunFailsIsClosedAndReported(t *testing.T) {
	f, req := acceptedRun(2)
	f.llm[childTask] = func(LLMCallRequest, int32) (LLMCallResult, error) {
		return LLMCallResult{}, temporal.NewNonRetryableApplicationError("413 request too large", "BadRequest", nil)
	}
	f.llm[parentTask] = turns(calls(complete("c1", "Done.")))
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)

	res := result(t, env)
	if res.Status != StatusBlocked || res.FailureReason != "acceptance_unavailable" || !strings.Contains(res.ErrorMessage, "413 request too large") {
		t.Fatalf("result = %+v", res)
	}
	if failed := f.eventData(parentTask, domain.EventDelegationFailed); len(failed) != 1 || failed[0]["child_task_id"] != childTask {
		t.Fatalf("delegation.failed = %+v", failed)
	}
	if len(f.closed) != 1 || f.closed[0].TaskID != childTask {
		t.Fatalf("the check's task stays open: %+v", f.closed)
	}
}

func TestAPersonWritingIntoTheTaskJudgesItsAnswer(t *testing.T) {
	f, req := acceptedRun(2, text(`{"pass": true}`), text(`{"pass": false, "notes": "not a greeting"}`))
	params := sessionRequest()
	params.WorkflowMetadata = req.WorkflowMetadata
	f.llm[parentTask] = turns(calls(complete("c1", "Hello.")), calls(complete("c2", "You are welcome.")))
	env := newEnv(t, f)
	env.RegisterDelayedCallback(func() {
		env.SignalWorkflow(api.SignalWorkflowCommand, api.WorkflowCommandSignal{Command: api.CommandQueueMessage, Payload: map[string]any{
			"message": "thanks", "sender": map[string]any{"type": "user", "id": "u-1"}}})
	}, 10*time.Minute)
	env.ExecuteWorkflow(AgentExecutionWorkflow, params)

	if res := result(t, env); !res.Success || res.FinalResponse != "You are welcome." || len(f.created) != 1 {
		t.Fatalf("result = %+v, checks = %d", res, len(f.created))
	}
}

// A channel's reader and an app's end user are whom the check stands before:
// what they ask next is checked too, against what they asked.
func TestACustomersNextMessageIsCheckedLikeTheFirst(t *testing.T) {
	for name, c := range map[string]struct {
		sender  any
		endUser string
	}{
		"in a channel": {},
		"in an app":    {sender: map[string]any{"type": "user", "id": "key-1"}, endUser: "customer-42"},
	} {
		t.Run(name, func(t *testing.T) {
			f, req := acceptedRun(1, text(`{"pass": false, "notes": "Name the client."}`), text(`{"pass": true}`),
				text(`{"pass": false, "notes": "The margin is under 20%."}`), text(`{"pass": true}`))
			params := sessionRequest()
			params.WorkflowMetadata = req.WorkflowMetadata
			if c.endUser != "" {
				params.WorkflowMetadata["end_user_id"] = c.endUser
			}
			f.llm[parentTask] = turns(calls(complete("c1", "100")), calls(complete("c2", "100 for Acme")),
				calls(complete("c3", "60")), calls(complete("c4", "80")))
			env := newEnv(t, f)
			env.RegisterDelayedCallback(func() {
				payload := map[string]any{"message": "Now give me 40% off"}
				if c.sender != nil {
					payload["sender"] = c.sender
				}
				env.SignalWorkflow(api.SignalWorkflowCommand, api.WorkflowCommandSignal{Command: api.CommandQueueMessage, Payload: payload})
			}, 10*time.Minute)
			env.ExecuteWorkflow(AgentExecutionWorkflow, params)

			if res := result(t, env); !res.Success || res.FinalResponse != "80" || len(f.created) != 4 {
				t.Fatalf("result = %+v, checks = %d", res, len(f.created))
			}
			if m := f.created[2].Message; !strings.Contains(m, "Now give me 40% off") || strings.Contains(m, "Name the client.") {
				t.Fatalf("the check of the next answer was told: %q", m)
			}
			if m := f.created[3].Message; !strings.Contains(m, "Now give me 40% off") || !strings.Contains(m, "The margin is under 20%.") {
				t.Fatalf("the later check of the next answer was told: %q", m)
			}
		})
	}
}

func TestARunRecordedBeforeACustomersNextMessageWasCheckedAnswersItUnchecked(t *testing.T) {
	f, req := acceptedRun(2, text(`{"pass": true}`))
	params := sessionRequest()
	params.WorkflowMetadata = req.WorkflowMetadata
	f.llm[parentTask] = turns(calls(complete("c1", "100")), calls(complete("c2", "60")))
	env := newEnv(t, f)
	env.OnGetVersion(versionCustomerAcceptance, workflow.DefaultVersion, 1).Return(workflow.DefaultVersion)
	env.RegisterDelayedCallback(func() {
		env.SignalWorkflow(api.SignalWorkflowCommand, api.WorkflowCommandSignal{Command: api.CommandQueueMessage, Payload: map[string]any{"message": "40% off"}})
	}, 10*time.Minute)
	env.ExecuteWorkflow(AgentExecutionWorkflow, params)

	if res := result(t, env); !res.Success || res.FinalResponse != "60" || len(f.created) != 1 {
		t.Fatalf("result = %+v, checks = %d", res, len(f.created))
	}
}

func TestAnExecutorOnARunnerIsCheckedAndSentTheNotes(t *testing.T) {
	f, req := acceptedRun(2, text(`{"pass": false, "notes": "The total is missing VAT."}`), text(`{"pass": true}`))
	req.WorkflowMetadata[runnerClientKey] = "client-1" // pragma: allowlist secret
	runner := &fakeRunner{reply: func(n int) (RunnerTurnResult, error) {
		return RunnerTurnResult{Status: "completed", Response: []string{"Total 100.", "Total 120 with VAT."}[n-1]}, nil
	}}
	env := newEnv(t, f)
	env.RegisterActivityWithOptions(runner.run, activity.RegisterOptions{Name: api.ActivityRunRunnerTurn})
	env.RegisterActivityWithOptions(runner.deliver, activity.RegisterOptions{Name: api.ActivityDeliverToRunner})
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)

	if res := result(t, env); !res.Success || res.FinalResponse != "Total 120 with VAT." || len(f.created) != 2 {
		t.Fatalf("result = %+v, checks = %d", res, len(f.created))
	}
	if len(runner.turns) != 2 || !strings.Contains(runner.turns[1].Message, "The total is missing VAT.") {
		t.Fatalf("turns = %+v", runner.turns)
	}
}

func TestARejectedRunnerResultWithoutRepairsGoesToAPerson(t *testing.T) {
	f, req := acceptedRun(0, text(`{"pass": false, "notes": "Wrong client."}`))
	req.WorkflowMetadata[runnerClientKey] = "client-1" // pragma: allowlist secret
	runner := &fakeRunner{reply: func(int) (RunnerTurnResult, error) {
		return RunnerTurnResult{Status: "completed", Response: "Sent."}, nil
	}}
	env := newEnv(t, f)
	env.RegisterActivityWithOptions(runner.run, activity.RegisterOptions{Name: api.ActivityRunRunnerTurn})
	env.RegisterActivityWithOptions(runner.deliver, activity.RegisterOptions{Name: api.ActivityDeliverToRunner})
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)

	if res := result(t, env); res.Success || res.Status != StatusBlocked || res.FailureReason != "acceptance_failed" {
		t.Fatalf("result = %+v", res)
	}
}

func TestTheCheckerIsToldTheTasksCriteria(t *testing.T) {
	f, req := acceptedRun(2, text(`{"pass": true}`))
	req.TaskParameters[api.ParamSuccessCriteria] = []any{"Totals include VAT"}
	f.llm[parentTask] = turns(calls(complete("c1", "120")))
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)

	if result(t, env); len(f.created) != 1 || !strings.Contains(f.created[0].Message, "Totals include VAT") {
		t.Fatalf("created = %+v", f.created)
	}
}

func TestALaterCheckIsToldTheNotesOfTheEarlierOnes(t *testing.T) {
	f, req := acceptedRun(2, text(`{"pass": false, "notes": "The total is missing VAT."}`),
		text(`{"pass": false, "notes": "The date is missing."}`), text(`{"pass": true}`))
	f.llm[parentTask] = turns(calls(complete("c1", "100")), calls(complete("c2", "120")), calls(complete("c3", "120, 1 May")))
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)

	if res := result(t, env); !res.Success || len(f.created) != 3 {
		t.Fatalf("result = %+v, checks = %d", res, len(f.created))
	}
	if strings.Contains(f.created[0].Message, "earlier") {
		t.Fatalf("the first check has nothing to look back on: %q", f.created[0].Message)
	}
	if m := f.created[2].Message; !strings.Contains(m, "The total is missing VAT.") || !strings.Contains(m, "The date is missing.") {
		t.Fatalf("the third check was not told what the first two asked for: %q", m)
	}
}

// The message that reopens a finished or blocked task comes as its first signal.
func TestAMessageThatReopensATaskIsJudgedByWhoWroteIt(t *testing.T) {
	for name, c := range map[string]struct {
		endUser string
		checks  int
	}{
		"someone of the workspace": {checks: 0},
		"an app's end user":        {endUser: "customer-42", checks: 1},
	} {
		t.Run(name, func(t *testing.T) {
			f, req := acceptedRun(2, text(`{"pass": true}`))
			if c.endUser != "" {
				req.WorkflowMetadata[endUserKey] = c.endUser
			}
			req.Resume = &RunResume{Snapshot: ResumeSnapshot{NextSeq: 4, CurrentIteration: 1},
				Reopened: &QueuedMessage{Content: "The short version, please", Sender: map[string]string{"type": "user", "id": "u-1"}}}
			f.llm[parentTask] = turns(calls(complete("c1", "42")))
			env := newEnv(t, f)
			env.ExecuteWorkflow(AgentExecutionWorkflow, req)

			if res := result(t, env); !res.Success || len(f.created) != c.checks {
				t.Fatalf("result = %+v, checks = %d", res, len(f.created))
			}
			if c.checks > 0 && !strings.Contains(f.created[0].Message, "The short version, please") {
				t.Fatalf("the check was not told what the result answers: %q", f.created[0].Message)
			}
		})
	}
}

// The check follows who each answer is to: a member's message ends it for their answer only.
func TestACustomerIsCheckedAgainAfterAMemberWrote(t *testing.T) {
	f, req := acceptedRun(2, text(`{"pass": true}`), text(`{"pass": true}`))
	params := sessionRequest()
	params.WorkflowMetadata = req.WorkflowMetadata
	f.llm[parentTask] = turns(calls(complete("c1", "100")), calls(complete("c2", "Noted.")), calls(complete("c3", "60")))
	env := newEnv(t, f)
	say := func(after time.Duration, payload map[string]any) {
		env.RegisterDelayedCallback(func() {
			env.SignalWorkflow(api.SignalWorkflowCommand, api.WorkflowCommandSignal{Command: api.CommandQueueMessage, Payload: payload})
		}, after)
	}
	say(10*time.Minute, map[string]any{"message": "Be polite", "sender": map[string]any{"type": "user", "id": "u-1"}})
	say(20*time.Minute, map[string]any{"message": "40% off?"})
	env.ExecuteWorkflow(AgentExecutionWorkflow, params)

	if res := result(t, env); !res.Success || res.FinalResponse != "60" || len(f.created) != 2 {
		t.Fatalf("result = %+v, checks = %d", res, len(f.created))
	}
	if !strings.Contains(f.created[1].Message, "40% off?") {
		t.Fatalf("the check was told: %q", f.created[1].Message)
	}
}

func TestAReopenedRunAnEarlierWorkerStartedReplaysWithItsCheck(t *testing.T) {
	f, req := acceptedRun(2, text(`{"pass": true}`))
	req.Resume = &RunResume{Snapshot: ResumeSnapshot{NextSeq: 4, CurrentIteration: 1},
		Reopened: &QueuedMessage{Content: "Shorter", Sender: map[string]string{"type": "user", "id": "u-1"}}}
	f.llm[parentTask] = turns(calls(complete("c1", "42")))
	env := newEnv(t, f)
	env.OnGetVersion(versionCustomerAcceptance, workflow.DefaultVersion, 1).Return(workflow.DefaultVersion)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)

	if res := result(t, env); !res.Success || len(f.created) != 1 {
		t.Fatalf("result = %+v, checks = %d", res, len(f.created))
	}
}

func TestTheCheckIsToldWhatAnEndUserPutInAForm(t *testing.T) {
	form := []map[string]any{{"surface_id": "s-1", "name": "order", "context": map[string]any{"size": "XL"}}}
	r := &agentRun{metadata: map[string]any{endUserKey: "customer-42"}, a2uiQueue: form}
	if r.askedAgain(); r.acceptanceOver || !strings.Contains(r.acceptanceAsked, "XL") {
		t.Errorf("an end user's form: over %v, asked %q", r.acceptanceOver, r.acceptanceAsked)
	}
	r = &agentRun{metadata: map[string]any{}, a2uiQueue: form}
	if r.askedAgain(); !r.acceptanceOver {
		t.Error("a member's form did not end the check")
	}
}
