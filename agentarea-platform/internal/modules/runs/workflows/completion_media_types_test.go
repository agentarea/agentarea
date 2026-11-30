package workflows

import (
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
)

func TestCompletionDeliversAFileAsTheMediaTypeItDeclares(t *testing.T) {
	f := newFakeRun()
	f.llm[parentTask] = turns(calls(ToolCall{ID: "call-1", Name: domain.ToolCompletion, Arguments: `{"result": "The estimate is ready.",
		"artifacts": ["outputs/smeta.json"],
		"media_types": [{"path": "outputs/smeta.json", "media_type": "Application/Vnd.Constractio.Smeta+JSON"},
		                {"path": "reports/summary.txt", "media_type": "text/plain; charset=utf-8"}]}`}))
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))

	if res := result(t, env); !res.Success {
		t.Fatalf("result = %+v", res)
	}
	if len(f.validated) != 1 {
		t.Fatalf("validations = %+v", f.validated)
	}
	v := f.validated[0]
	if strings.Join(v.DeclaredPaths, ",") != "outputs/smeta.json,reports/summary.txt" {
		t.Fatalf("declared = %v", v.DeclaredPaths)
	}
	if v.MediaTypes["outputs/smeta.json"] != "application/vnd.constractio.smeta+json" || v.MediaTypes["reports/summary.txt"] != "text/plain; charset=utf-8" {
		t.Fatalf("media types = %v", v.MediaTypes)
	}
}

func TestCompletionRefusesAMediaTypeThatIsNotOne(t *testing.T) {
	for _, bad := range []string{
		`"media_types": [{"path": "outputs/smeta.json", "media_type": "smeta"}]`,
		`"media_types": [{"path": "outputs/smeta.json", "media_type": "application/*"}]`,
		`"media_types": [{"path": "outputs/smeta.json", "media_type": "application/json"}, {"path": "outputs/smeta.json", "media_type": "text/plain"}]`,
		`"media_types": {"outputs/smeta.json": "application/json"}`,
		`"media_types": [{"path": "", "media_type": "application/json"}]`,
	} {
		f := newFakeRun()
		f.llm[parentTask] = turns(
			calls(ToolCall{ID: "call-1", Name: domain.ToolCompletion, Arguments: `{"result": "done", ` + bad + `}`}),
			calls(complete("call-2", "done")),
		)
		env := newEnv(t, f)
		env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))

		if res := result(t, env); !res.Success {
			t.Fatalf("%s: result = %+v", bad, res)
		}
		tools := f.messages(parentTask, "tool")
		if len(tools) < 1 || !strings.Contains(tools[0].Content, "invalid_completion_arguments") || !strings.Contains(tools[0].Content, "media_types") {
			t.Fatalf("%s: tool rows = %+v", bad, tools)
		}
		for _, v := range f.validated {
			if len(v.MediaTypes) > 0 {
				t.Fatalf("%s: a refused completion was validated: %+v", bad, f.validated)
			}
		}
	}
}
