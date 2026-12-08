package workflows

import (
	"fmt"
	"strings"
	"testing"
)

func sameSearch(id string) LLMCallResult {
	return calls(ToolCall{ID: id, Name: "search", Arguments: `{"q": "смета"}`})
}

// A model that keeps making the same call and getting the same result is told once, then stopped.
func TestARunRepeatingTheSameCallIsNudgedThenStopped(t *testing.T) {
	f := newFakeRun()
	f.llm[parentTask] = turns(sameSearch("s1"), sameSearch("s2"), sameSearch("s3"), sameSearch("s4"), calls(complete("s5", "never")))
	env := newEnv(t, f)
	req := request(nil)
	req.Policy.Execution.MaxModelTurns = intp(20)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)

	res := result(t, env)
	if res.Success || res.FailureReason != ReasonLoop || res.ReasoningIterations != 4 {
		t.Fatalf("result = %+v", res)
	}
	nudged := 0
	for _, m := range f.messages(parentTask, "user") {
		if strings.Contains(m.Content, "same result") {
			nudged++
		}
	}
	if nudged != 1 {
		t.Fatalf("nudges = %d, user rows %+v", nudged, f.messages(parentTask, "user"))
	}
}

// The same call whose result changes, a status checked until it is done, is progress.
func TestRepeatingACallWhoseResultChangesIsNotALoop(t *testing.T) {
	f := newFakeRun()
	n := 0
	f.tool = func(ToolCallRequest) (ToolCallResult, error) {
		n++
		return ToolCallResult{Success: true, Result: fmt.Sprintf("progress %d0%%", n), Source: "mcp"}, nil
	}
	f.llm[parentTask] = turns(sameSearch("s1"), sameSearch("s2"), sameSearch("s3"), sameSearch("s4"), sameSearch("s5"), calls(complete("s6", "done")))
	env := newEnv(t, f)
	req := request(nil)
	req.Policy.Execution.MaxModelTurns = intp(20)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)

	if res := result(t, env); !res.Success || res.FinalResponse != "done" {
		t.Fatalf("result = %+v", res)
	}
}

func silentShell(id, command string) LLMCallResult {
	return calls(ToolCall{ID: id, Name: "search", Arguments: `{"command": "` + command + `"}`})
}

// Different commands that all succeed silently are work, not a loop: the arguments count.
func TestDifferentCallsWithTheSameSilentResultAreNotALoop(t *testing.T) {
	f := newFakeRun()
	f.tool = func(ToolCallRequest) (ToolCallResult, error) {
		return ToolCallResult{Success: true, Result: `{"exit_code": 0, "stdout": "", "stderr": ""}`, Source: "mcp"}, nil
	}
	f.llm[parentTask] = turns(silentShell("s1", "mkdir out"), silentShell("s2", "cp a out/"), silentShell("s3", "sed -i s/x/y/ out/a"),
		silentShell("s4", "git add out"), calls(complete("s5", "done")))
	env := newEnv(t, f)
	req := request(nil)
	req.Policy.Execution.MaxModelTurns = intp(20)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)

	if res := result(t, env); !res.Success || res.FinalResponse != "done" {
		t.Fatalf("result = %+v", res)
	}
	for _, m := range f.messages(parentTask, "user") {
		if strings.Contains(m.Content, "same result") {
			t.Fatalf("nudged on different calls: %+v", m)
		}
	}
}
