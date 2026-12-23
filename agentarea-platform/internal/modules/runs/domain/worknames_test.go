package domain

import (
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

const definition = "5f0e3c52-1f7c-4d55-9c39-0d6d1c0c7a11"

func TestARuleOnASavedTaskOrItsAgentReachesTheTaskHoweverItIsRun(t *testing.T) {
	work := api.TaskStep{Name: "Черновик", DefinitionID: definition, AgentID: "writer"}
	cfg := api.RunConfig{
		Delegates: map[string]api.Delegate{"run_task": {AgentID: "writer", Saved: &api.SavedTask{Work: work}}},
	}
	policy := func(rule string) api.Policy {
		return api.Policy{Approval: &api.ApprovalPolicy{EscalationRules: []string{rule}}}
	}
	for _, c := range []struct {
		rule                string
		tool, step ToolAction
	}{
		{"task:" + definition, ToolRequireApproval, ToolRequireApproval},
		{"task:other", ToolAllow, ToolAllow},
		{"agent:writer", ToolRequireApproval, ToolRequireApproval},
	} {
		tool, _ := DecideToolPolicy(policy(c.rule), "run_task", NamesFor(&cfg, "run_task"))
		if step := DecideStepPolicy(policy(c.rule), work); tool != c.tool || step != c.step {
			t.Errorf("%s: tool %s, step %s", c.rule, tool, step)
		}
	}
}

func TestAllowingAnAgentDoesNotAllowItsSavedTasks(t *testing.T) {
	names := WorkNames(api.TaskStep{DefinitionID: definition, AgentID: "writer"})
	for rule, want := range map[string]ToolAction{"agent:writer": ToolDeny, "run_task": ToolDeny, "task:" + definition: ToolAllow} {
		if got, _ := DecideToolPolicy(api.Policy{Tools: &api.ToolsPolicy{Allowed: []string{rule}}}, "run_task", names); got != want {
			t.Errorf("allowlist of %s: %s", rule, got)
		}
	}
}

func TestASavedTasksToolIsNamedAfterItAndItsID(t *testing.T) {
	for name, want := range map[string]string{
		"Weekly report!":                                "run_task_weekly_report_5f0e3c52",
		"Черновик поста":                                "run_task_5f0e3c52",
		"A very long name of a saved task that goes on": "run_task_a_very_long_name_of_a_saved_task_5f0e3c52",
	} {
		if got := SavedTaskToolName(name, definition); got != want || len(got) > 64 {
			t.Errorf("%q: %s", name, got)
		}
	}
}

func TestStepApprovalsAreRefusedOnlyByTheStartItself(t *testing.T) {
	for want, list := range map[bool][]map[string]any{
		true:  {nil, {api.ParamTriggerID: "t"}, {api.ParamInteraction: map[string]any{"channel": "none"}}},
		false: {{api.ParamInteraction: map[string]any{"allow_approvals": false}}, {api.ParamInteraction: "none"}},
	} {
		for _, params := range list {
			if got := StepApprovalsAllowed(params); got != want {
				t.Errorf("%v: %v", params, got)
			}
		}
	}
}
