package workflows

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"go.temporal.io/sdk/testsuite"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
)

func pendingApprovals(t *testing.T, env *testsuite.TestWorkflowEnvironment) []api.PendingEscalationView {
	t.Helper()
	v, err := env.QueryWorkflow(api.QueryPendingEscalation)
	if err != nil {
		t.Errorf("query: %v", err)
		return nil
	}
	var out []api.PendingEscalationView
	if err := v.Get(&out); err != nil {
		t.Errorf("pending: %v", err)
	}
	return out
}

func decide(t *testing.T, env *testsuite.TestWorkflowEnvironment, approved bool, comment string) {
	t.Helper()
	pending := pendingApprovals(t, env)
	if len(pending) != 1 {
		t.Errorf("pending = %+v", pending)
		return
	}
	env.SignalWorkflow(api.SignalResolveEscalation, api.ResolveEscalationSignal{EscalationID: pending[0].EscalationID, Approved: approved, ResolvedBy: "user-1", Comment: comment})
}

func TestAStepAPolicyHoldsStartsOnceAPersonApprovesIt(t *testing.T) {
	f, req := steppedRun(t, step("brief"), step("text", "brief"))
	req.Policy.Approval = &api.ApprovalPolicy{EscalationRules: []string{"task:def-text"}}
	env := newEnv(t, f)
	env.RegisterDelayedCallback(func() {
		if got := f.createdSteps(); !slices.Equal(got, []string{"brief"}) {
			t.Errorf("before the decision: %v", got)
		}
		if st := f.lastStatus(parentTask); st.Status != "waiting_for_approval" {
			t.Errorf("status = %s", st.Status)
		}
		if p := pendingApprovals(t, env); len(p) == 1 {
			results, _ := p[0].ToolArgs["results"].(map[string]any)
			if p[0].ToolArgs["step"] != "Task text" || p[0].ToolArgs["task"] != "Do text" || results["brief"] != "brief done" {
				t.Errorf("the person is shown %+v", p[0].ToolArgs)
			}
		}
		decide(t, env, true, "Make it shorter")
	}, time.Hour)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)

	if res := result(t, env); !res.Success || res.FinalResponse != "text done" {
		t.Fatalf("result = %+v", res)
	}
	if msg := f.createdStep(t, "text").Message; !strings.Contains(msg, "Make it shorter") || !strings.Contains(msg, "brief done") {
		t.Fatalf("the step was asked %q", msg)
	}
	events := f.events(parentTask)
	if a, b := slices.Index(events, domain.EventApprovalDecided), slices.Index(events, domain.EventApprovalRequested); b < 0 || a < b {
		t.Fatalf("events = %v", events)
	}
}

func TestARefusedStepFailsTheTaskAndARetryAsksAgain(t *testing.T) {
	f, req := steppedRun(t, step("brief"), step("text", "brief"))
	req.Policy.Approval = &api.ApprovalPolicy{EscalationRules: []string{"agent:agent-text"}}
	env := newEnv(t, f)
	env.RegisterDelayedCallback(func() { decide(t, env, false, "Wrong topic") }, time.Hour)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)

	res := result(t, env)
	if res.Success || !strings.Contains(res.ErrorMessage, "Wrong topic") || slices.Contains(f.createdSteps(), "text") {
		t.Fatalf("result = %+v, steps %v", res, f.createdSteps())
	}
	if st := f.lastStatus(parentTask); st.Status != StatusFailed || len(st.Steps.Done) != 1 {
		t.Fatalf("status = %+v", st)
	}

	f, _ = steppedRun(t, step("brief"), step("text", "brief"))
	env = newEnv(t, f)
	env.RegisterDelayedCallback(func() { decide(t, env, true, "") }, time.Hour)
	env.ExecuteWorkflow(AgentExecutionWorkflow, stoppedAt(req, RunResume{Retry: true}, "brief"))
	if res := result(t, env); !res.Success || !slices.Equal(f.createdSteps(), []string{"text"}) {
		t.Fatalf("retry = %+v, steps %v", res, f.createdSteps())
	}
}

func TestAStepBesideOneThatWaitsForApprovalGoesOn(t *testing.T) {
	f, req := steppedRun(t, step("left"), step("right"), step("after", "right"))
	req.Policy.Approval = &api.ApprovalPolicy{EscalationRules: []string{"task:def-left"}}
	env := newEnv(t, f)
	env.RegisterDelayedCallback(func() {
		if got := f.createdSteps(); !slices.Equal(got, []string{"right", "after"}) {
			t.Errorf("while left waits: %v", got)
		}
		if st := f.lastStatus(parentTask); st.Status != "waiting_for_approval" {
			t.Errorf("status = %s", st.Status)
		}
		decide(t, env, true, "")
	}, time.Hour)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)
	if res := result(t, env); !res.Success || len(f.createdSteps()) != 3 {
		t.Fatalf("result = %+v, steps %v", res, f.createdSteps())
	}
}

func TestAFailedStepEndsTheWaitForAnothersApproval(t *testing.T) {
	f, req := steppedRun(t, step("held"), step("broken"))
	f.refuse = map[string]string{"broken": "agent is archived"}
	req.Policy.Approval = &api.ApprovalPolicy{EscalationRules: []string{"task:def-held"}}
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)
	res := result(t, env)
	if res.Success || slices.Contains(f.createdSteps(), "held") {
		t.Fatalf("result = %+v, steps %v", res, f.createdSteps())
	}
	if d := f.eventData(parentTask, domain.EventApprovalDecided); len(d) != 1 || d[0]["approved"] != false {
		t.Fatalf("decisions = %+v", d)
	}
}

func TestAStepIsRefusedByPolicyOrForWantOfAnyoneToAsk(t *testing.T) {
	for name, c := range map[string]struct {
		set  func(*AgentRunRequest)
		want string
	}{
		"denied task":  {func(r *AgentRunRequest) { r.Policy.Tools = &api.ToolsPolicy{Denied: []string{"task:def-text"}} }, "not permitted by policy"},
		"denied agent": {func(r *AgentRunRequest) { r.Policy.Tools = &api.ToolsPolicy{Denied: []string{"agent:agent-text"}} }, "not permitted by policy"},
		"no one to ask": {func(r *AgentRunRequest) {
			r.Policy.Approval = &api.ApprovalPolicy{EscalationRules: []string{"task:def-text"}}
			r.TaskParameters = map[string]any{"interaction": map[string]any{"allow_approvals": false}}
		}, "no one to ask"},
	} {
		f, req := steppedRun(t, step("brief"), step("text", "brief"))
		c.set(&req)
		env := newEnv(t, f)
		env.ExecuteWorkflow(AgentExecutionWorkflow, req)
		if res := result(t, env); res.Success || !strings.Contains(res.ErrorMessage, c.want) || slices.Contains(f.createdSteps(), "text") {
			t.Errorf("%s: %+v, steps %v", name, res, f.createdSteps())
		}
	}
	f, req := steppedRun(t, step("brief"))
	req.Policy.Tools = &api.ToolsPolicy{Allowed: []string{"search"}}
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)
	if res := result(t, env); !res.Success {
		t.Fatalf("an allowlist of the agent's tools stopped a step: %+v", res)
	}
}

func TestAStepOfAScheduledTaskWaitsForItsApproval(t *testing.T) {
	f, req := steppedRun(t, step("held"))
	req.TaskParameters[api.ParamTriggerID] = "trigger-1"
	req.Policy.Approval = &api.ApprovalPolicy{EscalationRules: []string{"task:def-held"}}
	env := newEnv(t, f)
	env.RegisterDelayedCallback(func() { decide(t, env, true, "") }, 30*time.Hour)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)
	if res := result(t, env); !res.Success || !slices.Equal(f.createdSteps(), []string{"held"}) {
		t.Fatalf("result = %+v, steps %v", res, f.createdSteps())
	}
}

func TestStoppingTheTaskEndsTheWaitForApproval(t *testing.T) {
	f, req := steppedRun(t, step("held"))
	req.Policy.Approval = &api.ApprovalPolicy{EscalationRules: []string{"task:def-held"}}
	env := newEnv(t, f)
	env.RegisterDelayedCallback(env.CancelWorkflow, time.Hour)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)
	if !env.IsWorkflowCompleted() || len(f.createdSteps()) != 0 || f.lastStatus(parentTask).Status != StatusCancelled {
		t.Fatalf("completed %v, steps %v, status %+v", env.IsWorkflowCompleted(), f.createdSteps(), f.lastStatus(parentTask))
	}
}

func savedTaskRun() (*fakeRun, AgentRunRequest, string) {
	saved := &api.SavedTask{Work: step("draft"), Steps: []api.TaskStep{step("one")}}
	saved.Work.Key, saved.Work.Acceptance = "", &api.Acceptance{AgentID: "agent-9", Repairs: 1}
	saved.Work.Parameters = map[string]any{api.ParamConnections: []any{map[string]any{"id": "conn-1", "allowed_tools": []any{"list"}}}}
	name := "run_task_draft"
	f := newFakeRun()
	f.cfg.Delegates = map[string]api.Delegate{name: {AgentID: "agent-draft", AgentName: "Agent draft", Saved: saved}}
	f.cfg.Tools = append(f.cfg.Tools, api.ToolDefinition{Name: name, Parameters: map[string]any{"type": "object"}})
	f.llm[parentTask] = turns(calls(ToolCall{ID: "call-1", Name: name, Arguments: `{"message": "About prices"}`}), calls(complete("call-2", "done")))
	f.llm[stepTask("")] = turns(calls(complete("c", "draft done")))
	f.llm[stepTask("one")] = turns(calls(complete("c", "one done")))
	return f, request(nil), name
}

func TestAnAgentRunsASavedTaskAsATool(t *testing.T) {
	f, req, _ := savedTaskRun()
	f.llm[childTask] = turns(text(`{"pass": true, "notes": ""}`))
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)
	if res := result(t, env); !res.Success || res.FinalResponse != "done" {
		t.Fatalf("result = %+v", res)
	}
	got := f.created[0]
	if !got.SavedTask || got.Step == nil || got.Step.DefinitionID != "def-draft" || len(got.Steps) != 1 || got.TargetAgentID != "agent-draft" ||
		!strings.HasPrefix(got.Message, "Do draft") || !strings.Contains(got.Message, "About prices") {
		t.Fatalf("created %+v", got)
	}
	if !slices.Contains(f.createdSteps(), "one") {
		t.Fatalf("the saved task's steps did not run: %v", f.createdSteps())
	}
	if !slices.ContainsFunc(f.created, func(c CreateDelegationTaskRequest) bool { return c.Acceptance }) {
		t.Fatal("the saved task's result was not checked")
	}
	if !slices.ContainsFunc(f.resolves, func(r ResolveRunConfigRequest) bool {
		return r.TaskID == stepTask("") && slices.Equal(r.Selections.ConnectionTools["conn-1"], []string{"list"})
	}) {
		t.Fatalf("the saved task runs without its connection: %+v", f.resolves)
	}
	if tools := f.messages(parentTask, "tool"); len(tools) == 0 || !strings.Contains(tools[0].Content, "one done") {
		t.Fatalf("the agent was told %+v", tools)
	}
}

func TestARuleOnASavedTaskHoldsItsTool(t *testing.T) {
	f, req, _ := savedTaskRun()
	req.Policy.Approval = &api.ApprovalPolicy{EscalationRules: []string{"task:def-draft"}}
	env := newEnv(t, f)
	env.RegisterDelayedCallback(func() {
		if len(f.created) != 0 {
			t.Errorf("it started before the decision: %+v", f.created)
		}
		decide(t, env, false, "Not today")
	}, time.Hour)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)
	if res := result(t, env); !res.Success || len(f.created) != 0 {
		t.Fatalf("result = %+v, created %+v", res, f.created)
	}
}

func TestARunThatBrokeDoesNotStartTheStepThatWaited(t *testing.T) {
	f, req := steppedRun(t, step("held"), step("broken"))
	f.handOverErr = errors.New("no room on the disk")
	f.spendErr = errors.New("the ledger is gone")
	req.Policy.Approval = &api.ApprovalPolicy{EscalationRules: []string{"task:def-held"}}
	env := newEnv(t, f)
	late := false
	env.RegisterDelayedCallback(func() { late = true }, 20*time.Hour)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)
	if !env.IsWorkflowCompleted() || late || slices.Contains(f.createdSteps(), "held") {
		t.Fatalf("completed %v, waited %v, steps %v", env.IsWorkflowCompleted(), late, f.createdSteps())
	}
}
