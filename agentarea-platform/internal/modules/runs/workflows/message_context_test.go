package workflows

import (
	"strings"
	"testing"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
)

// What surrounds a chat message goes with it, for the first message and a follow-up, and the
// person's own words stay theirs.
func TestAChatRunKeepsTheContextBesideEachMessage(t *testing.T) {
	f := newFakeRun()
	f.cfg.Tools[0].Title = "Поиск"
	f.llm[parentTask] = turns(calls(search("a1")), calls(complete("a2", "first")), calls(complete("b1", "second")))
	env := newEnv(t, f)
	req := sessionRequest()
	req.TaskParameters[api.ParamMessageContext] = "## The chat"
	req.TaskParameters[api.ParamDeliveryAddress] = map[string]any{"type": "telegram", "presentation": "concise"}
	env.RegisterDelayedCallback(func() {
		env.SignalWorkflow(api.SignalWorkflowCommand, api.WorkflowCommandSignal{Command: api.CommandQueueMessage,
			Payload: map[string]any{"message": "and now?", "context": "## Said since"}})
	}, 10*time.Minute)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)
	result(t, env)

	said := f.messages(parentTask, "user")
	if len(said) != 2 || said[0].Content != "Find the answer" || said[0].Meta[domain.MetaContext] != "## The chat" ||
		said[1].Content != "and now?" || said[1].Meta[domain.MetaContext] != "## Said since" {
		t.Fatalf("messages = %+v", said)
	}
	if system := f.messages(parentTask, "system"); len(system) == 0 || !strings.Contains(system[0].Content, "# Progress in the chat") {
		t.Error("the agent is not asked to say what it does in a chat")
	}
	if called := f.eventData(parentTask, "tool.call"); len(called) == 0 || called[0]["title"] != "Поиск" {
		t.Errorf("tool.call = %+v", called)
	}
}

func TestARunNobodyFollowsInAChatIsNotAskedToNarrate(t *testing.T) {
	f := newFakeRun()
	f.llm[parentTask] = turns(calls(complete("a1", "done")))
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))
	result(t, env)
	if system := f.messages(parentTask, "system"); len(system) != 1 || strings.Contains(system[0].Content, "# Progress in the chat") {
		t.Fatalf("system = %+v", system)
	}
}
