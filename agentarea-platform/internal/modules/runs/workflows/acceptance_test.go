package workflows

import (
	"encoding/json"
	"strings"
	"testing"

	"go.temporal.io/sdk/workflow"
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
	if !strings.Contains(string(rows), `acceptance_failed`) || !strings.Contains(string(rows), "The total is missing VAT.") ||
		!strings.Contains(string(rows), "Their requirements for this result") {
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
