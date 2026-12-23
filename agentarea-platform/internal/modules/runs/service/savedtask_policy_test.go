package service

import (
	"context"
	"errors"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/durable"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	agentsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

const draftTask = "5f0e3c52-1f7c-4d55-9c39-0d6d1c0c7a11"

type savedStanding struct{ agentsapi.Standing }

func (savedStanding) TaskDefinition(_ context.Context, _ scope.Workspace, id string) (agentsapi.TaskDef, bool, error) {
	return agentsapi.TaskDef{ID: draftTask, AgentID: "writer"}, id == draftTask, nil
}

func TestARuleOnASavedTaskReachesTheToolThatRunsAnyOfThem(t *testing.T) {
	tool := &fakeTool{out: ToolOutput{Success: true, Result: "ok"}}
	s := New(Deps{Pricing: eurPricing{}, Tools: map[string]ToolCaller{"code": tool}, SavedTasks: savedStanding{}, Log: quiet()})
	call := func(args map[string]any, p api.Policy, granted bool) (ToolResult, error) {
		return s.ExecuteTool(context.Background(), testPrincipal(), ToolCall{TaskID: "t1", ToolName: "task_definitions_run", Args: args, Policy: p,
			PolicyApprovalGranted: granted, Binding: api.ToolBinding{Source: "code", Code: &api.CodeBinding{Namespace: "agentarea/task_definitions", Method: "run"}}})
	}
	// Every spelling the tool itself would read as the task.
	for _, args := range []map[string]any{{"definition_id": draftTask}, {"Definition_ID": draftTask}, {"definition_id": "(" + draftTask + ")"},
		{"definition_id": "5F0E3C521F7C4D559C390D6D1C0C7A11"}, {"definition_id": "urn:uuid:" + draftTask}} {
		for _, rule := range []string{"task:" + draftTask, "agent:writer"} {
			if out, err := call(args, api.Policy{Tools: &api.ToolsPolicy{Denied: []string{rule}}}, false); err != nil || out.Out.Success {
				t.Errorf("%v under a deny on %s: %+v %v", args, rule, out, err)
			}
			held := api.Policy{Approval: &api.ApprovalPolicy{EscalationRules: []string{rule}}}
			_, err := call(args, held, false)
			app, ok := errors.AsType[*durable.ApplicationError](err)
			if !ok || app.Type != "EscalationRequiredError" || !app.NonRetryable {
				t.Errorf("%v held by %s: %v", args, rule, err)
			}
		}
	}
	if len(tool.calls) != 0 {
		t.Fatalf("it ran: %+v", tool.calls)
	}
	held := api.Policy{Approval: &api.ApprovalPolicy{EscalationRules: []string{"task:" + draftTask}}}
	if out, err := call(map[string]any{"definition_id": draftTask}, held, true); err != nil || !out.Out.Success {
		t.Fatalf("approved: %+v %v", out, err)
	}
	if out, err := call(map[string]any{"definition_id": "11111111-1f7c-4d55-9c39-0d6d1c0c7a11"}, held, false); err != nil || !out.Out.Success {
		t.Fatalf("another task: %+v %v", out, err)
	}
}
