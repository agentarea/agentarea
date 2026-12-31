package workflows

import (
	"strings"
	"testing"

	"go.temporal.io/sdk/workflow"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
)

func runOneCall(t *testing.T, f *fakeRun, c ToolCall, setup ...func(*AgentRunRequest)) {
	t.Helper()
	f.llm[parentTask] = turns(calls(c), calls(complete("done-1", "done")))
	env := newEnv(t, f)
	req := request(nil)
	for _, s := range setup {
		s(&req)
	}
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)
	if res := result(t, env); !res.Success {
		t.Fatalf("result = %+v", res)
	}
}

func refused(t *testing.T, f *fakeRun, id string) {
	t.Helper()
	tools := f.messages(parentTask, "tool")
	if len(tools) == 0 || tools[0].ToolCallID != id || tools[0].Content != invalidArguments {
		t.Fatalf("tool rows = %+v, want %s refused", tools, id)
	}
	for _, e := range f.eventData(parentTask, domain.EventToolResult) {
		if e["tool_call_id"] == id && e["success"] == false && e["error"] == invalidArguments {
			return
		}
	}
	t.Fatalf("no failed tool result event for %s", id)
}

func TestACallWithArgumentsThatAreNotAnObjectIsNotExecuted(t *testing.T) {
	for name, raw := range map[string]string{
		"broken": `{"to":"bob", "dry_run": tru`, "truncated": `{"to":"bo`, "array": `["bob"]`,
		"string": `"bob"`, "number": `3`, "two objects": `{}{}`,
	} {
		t.Run(name, func(t *testing.T) {
			f := newFakeRun()
			runOneCall(t, f, ToolCall{ID: "call-1", Name: "search", Arguments: raw})
			if len(f.toolCalls) != 0 {
				t.Fatalf("tool ran with %+v", f.toolCalls[0].Args)
			}
			refused(t, f, "call-1")
		})
	}
}

func TestACallWithNoArgumentsRunsWithAnEmptyObject(t *testing.T) {
	for _, raw := range []string{"", "  ", "{}", "null"} {
		f := newFakeRun()
		runOneCall(t, f, ToolCall{ID: "call-1", Name: "search", Arguments: raw})
		if len(f.toolCalls) != 1 || f.toolCalls[0].Args == nil || len(f.toolCalls[0].Args) != 0 {
			t.Fatalf("arguments %q: tool calls = %+v", raw, f.toolCalls)
		}
	}
}

// A denied call stays a denial in the record, whatever its arguments look like.
func TestInvalidArgumentsDoNotHideAPolicyDenial(t *testing.T) {
	f := newFakeRun()
	runOneCall(t, f, ToolCall{ID: "call-1", Name: "search", Arguments: `{"q":`}, func(r *AgentRunRequest) {
		r.Policy.Tools = &api.ToolsPolicy{Denied: []string{"search"}}
	})
	if len(f.toolCalls) != 0 {
		t.Fatalf("tool calls = %+v", f.toolCalls)
	}
	for _, e := range f.eventData(parentTask, domain.EventToolResult) {
		if e["tool_call_id"] == "call-1" && e["denied_by_policy"] == true {
			return
		}
	}
	t.Fatal("the denial was not recorded")
}

func TestInvalidArgumentsAskNoApproval(t *testing.T) {
	f := newFakeRun()
	runOneCall(t, f, ToolCall{ID: "call-1", Name: "search", Arguments: `{"q":`}, func(r *AgentRunRequest) {
		r.Policy.Approval = &api.ApprovalPolicy{EscalationRules: []string{"search"}}
	})
	for _, e := range f.events(parentTask) {
		if e == domain.EventApprovalRequested {
			t.Fatal("a person was asked to approve a call that cannot run")
		}
	}
	refused(t, f, "call-1")
}

func TestInvalidArgumentsStartNoDelegation(t *testing.T) {
	f := newFakeRun()
	f.cfg.Tools = append(f.cfg.Tools, api.ToolDefinition{Name: "delegate_to_helper", Parameters: map[string]any{"type": "object"}})
	f.cfg.Delegates = map[string]api.Delegate{"delegate_to_helper": {AgentID: "agent-2", AgentName: "helper"}}
	runOneCall(t, f, ToolCall{ID: "call-1", Name: "delegate_to_helper", Arguments: `{"message": "summ`})
	if len(f.created) != 0 {
		t.Fatalf("created = %+v", f.created)
	}
	refused(t, f, "call-1")
}

func TestInvalidArgumentsAskTheUserNothing(t *testing.T) {
	f := newFakeRun()
	runOneCall(t, f, ToolCall{ID: "call-1", Name: domain.ToolRequestUserInput, Arguments: `{"question": "Which`})
	for _, e := range f.events(parentTask) {
		if e == domain.EventInputRequest {
			t.Fatal("the user was asked a question the model never completed")
		}
	}
	refused(t, f, "call-1")
}

func TestAValidCallBesideAnInvalidOneStillRuns(t *testing.T) {
	f := newFakeRun()
	f.llm[parentTask] = turns(
		calls(
			ToolCall{ID: "call-1", Name: "search", Arguments: `{"q":`},
			ToolCall{ID: "call-2", Name: "search", Arguments: `{"q":"x"}`},
			complete("call-3", "early"),
		),
		calls(complete("call-4", "done")),
	)
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))

	if res := result(t, env); res.FinalResponse != "done" || res.TotalToolCalls != 2 {
		t.Fatalf("result = %+v", res)
	}
	if len(f.toolCalls) != 1 || f.toolCalls[0].ToolCallID != "call-2" {
		t.Fatalf("tool calls = %+v", f.toolCalls)
	}
	refused(t, f, "call-1")
}

// A history recorded before the refusal ran the tool with {}; it must replay so.
func TestAHistoryFromBeforeTheRefusalStillRunsTheTool(t *testing.T) {
	f := newFakeRun()
	f.llm[parentTask] = turns(calls(ToolCall{ID: "call-1", Name: "search", Arguments: `{"q":`}), calls(complete("call-2", "done")))
	env := newEnv(t, f)
	env.OnGetVersion(versionRefuseInvalidArguments, workflow.DefaultVersion, 1).Return(workflow.DefaultVersion)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))

	result(t, env)
	if len(f.toolCalls) != 1 || len(f.toolCalls[0].Args) != 0 {
		t.Fatalf("tool calls = %+v", f.toolCalls)
	}
	if tools := f.messages(parentTask, "tool"); strings.HasPrefix(tools[0].Content, "Not executed") {
		t.Fatalf("tool rows = %+v", tools)
	}
}
