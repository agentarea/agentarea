package workflows

import (
	"reflect"
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
)

const createIssue = "mcp__github__create_issue"

func onDemandRun() *fakeRun {
	f := newFakeRun()
	f.cfg.OnDemand = []api.ToolSource{{Name: "github", Kind: api.SourceMCP, Tools: []api.ToolDefinition{{Name: createIssue, Description: "Create an issue.",
		Parameters: map[string]any{"type": "object", "required": []any{"title"}, "properties": map[string]any{"title": map[string]any{"type": "string"}}}}}}}
	f.cfg.Bindings[createIssue] = api.ToolBinding{Source: "mcp", PolicyNames: []string{"conn:gh:create_issue"}, MCP: &api.MCPBinding{InstanceID: "gh", RawName: "create_issue"}}
	return f
}

func TestAToolOnDemandIsLoadedAndCalledAsItself(t *testing.T) {
	f := onDemandRun()
	var lists [][]api.ToolDefinition
	var catalogs []string
	script := turns(
		calls(ToolCall{ID: "c1", Name: domain.ToolLoadTools, Arguments: `{"tool_names":["` + createIssue + `"]}`}),
		calls(ToolCall{ID: "c2", Name: createIssue, Arguments: `{"title":"Bug"}`}),
		text("Done."))
	f.llm[parentTask] = func(req LLMCallRequest, n int32) (LLMCallResult, error) {
		f.mu.Lock()
		lists = append(lists, req.Tools)
		catalogs = append(catalogs, req.ToolCatalog)
		f.mu.Unlock()
		return script(req, n)
	}
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))
	if err := env.GetWorkflowError(); err != nil {
		t.Fatal(err)
	}
	for _, c := range catalogs {
		if !strings.Contains(c, "- "+createIssue+": Create an issue.") {
			t.Fatalf("the model is not told of the tool: %q", c)
		}
	}
	if len(lists) != 3 || !reflect.DeepEqual(lists[0], lists[1]) || !reflect.DeepEqual(lists[1], lists[2]) {
		t.Fatal("the model's tool list changed within the run")
	}
	for _, d := range lists[0] {
		if d.Name == createIssue {
			t.Fatal("a tool on demand is in the list")
		}
	}
	if len(f.toolCalls) != 1 || f.toolCalls[0].ToolName != createIssue || f.toolCalls[0].Args["title"] != "Bug" || f.toolCalls[0].Binding.MCP.RawName != "create_issue" {
		t.Fatalf("calls %+v", f.toolCalls)
	}
	answers := f.messages(parentTask, "tool")
	if !strings.Contains(answers[0].Content, `"required":["title"]`) || answers[1].Name != createIssue || answers[1].ToolCallID != "c2" {
		t.Fatalf("answers %+v", answers)
	}
	events := f.eventData(parentTask, domain.EventToolResult)
	if last := events[len(events)-1]; last["tool_name"] != createIssue || last["tool_call_id"] != "c2" {
		t.Fatalf("event %+v", last)
	}
}

func TestMistakesWithToolsOnDemandAreAnsweredWithoutACall(t *testing.T) {
	denied := &api.ToolsPolicy{Denied: []string{"conn:gh:create_issue"}}
	for name, c := range map[string]struct {
		call   ToolCall
		policy *api.ToolsPolicy
		want   string
	}{
		"no required argument": {ToolCall{ID: "c1", Name: createIssue, Arguments: `{}`}, nil, "Not called: it needs title.\n\n## " + createIssue},
		"no tool":              {ToolCall{ID: "c1", Name: domain.ToolCallTool, Arguments: `{"arguments":{}}`}, nil, "tool_name must be the exact name"},
		"unknown tool":         {ToolCall{ID: "c1", Name: "mcp__github__nope", Arguments: `{}`}, nil, "tool is not available"},
		"denied tool":          {ToolCall{ID: "c1", Name: createIssue, Arguments: `{"title":"Bug"}`}, denied, "denied by policy"},
	} {
		t.Run(name, func(t *testing.T) {
			f := onDemandRun()
			f.llm[parentTask] = turns(calls(c.call), text("Done."))
			req := request(nil)
			req.Policy.Tools = c.policy
			env := newEnv(t, f)
			env.ExecuteWorkflow(AgentExecutionWorkflow, req)
			if err := env.GetWorkflowError(); err != nil {
				t.Fatal(err)
			}
			if got := f.messages(parentTask, "tool")[0]; len(f.toolCalls) != 0 || !strings.Contains(got.Content, c.want) {
				t.Fatalf("calls %+v answer %+v", f.toolCalls, got)
			}
		})
	}
}
