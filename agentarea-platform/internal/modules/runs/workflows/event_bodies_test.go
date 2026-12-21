package workflows

import (
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
)

// The log keeps what the run said whole: a reply, its reasoning, a tool's
// arguments and its error are never cut or swapped for a marker.
func TestTheLogKeepsALongReplyAndItsReasoningWhole(t *testing.T) {
	reply := strings.Repeat("Сравнение смет, пункт. ", 200)
	thinking := strings.Repeat("думаю ", 600)
	f := newFakeRun()
	r := text(reply)
	r.Thinking = thinking
	f.llm[parentTask] = turns(r)
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))
	result(t, env)

	completed := f.eventData(parentTask, domain.EventLLMCompleted)
	if len(completed) == 0 {
		t.Fatal("no llm.call.completed")
	}
	if got := completed[0]["content"]; got != reply {
		t.Fatalf("content cut: %d of %d chars", len([]rune(got.(string))), len([]rune(reply)))
	}
	if got := completed[0]["thinking"]; got != thinking {
		t.Fatalf("thinking = %.80v", got)
	}
}

func TestTheLogKeepsAFailedToolsErrorAndArgumentsWhole(t *testing.T) {
	query := strings.Repeat("q", 3000)
	reason := "file not found: /workspace/inputs/report.pdf"
	f := newFakeRun()
	f.tool = func(ToolCallRequest) (ToolCallResult, error) {
		return ToolCallResult{Success: false, Error: reason, Source: "mcp"}, nil
	}
	f.llm[parentTask] = turns(
		calls(ToolCall{ID: "call-1", Name: "search", Arguments: `{"q": "` + query + `"}`}),
		text("done"),
	)
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))
	result(t, env)

	call := f.eventData(parentTask, domain.EventToolCall)
	if args, _ := call[0]["arguments"].(map[string]any); args["q"] != query {
		t.Fatalf("tool.call arguments = %.80v", call[0]["arguments"])
	}
	res := f.eventData(parentTask, domain.EventToolResult)
	if res[0]["error"] != reason {
		t.Fatalf("tool.result error = %v", res[0]["error"])
	}
}

// A tool's output is the tool message's body; the event is its header.
func TestAToolResultsBodyIsItsMessageNotItsEvent(t *testing.T) {
	out := strings.Repeat("row\n", 1500)
	f := newFakeRun()
	f.tool = func(ToolCallRequest) (ToolCallResult, error) {
		return ToolCallResult{Success: true, Result: out, Source: "mcp"}, nil
	}
	f.llm[parentTask] = turns(calls(ToolCall{ID: "call-1", Name: "search", Arguments: `{"q": "x"}`}), text("done"))
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))
	result(t, env)

	res := f.eventData(parentTask, domain.EventToolResult)
	if _, has := res[0]["result"]; has {
		t.Fatalf("tool.result event carries the body: %.80v", res[0]["result"])
	}
	tools := f.messages(parentTask, "tool")
	if len(tools) != 1 || tools[0].Content != out {
		t.Fatalf("tool message = %+v", tools)
	}
}
