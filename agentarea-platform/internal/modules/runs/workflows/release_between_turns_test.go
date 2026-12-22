package workflows

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

// browserChat is a chat whose first turn calls an MCP tool; reply, when set,
// is when the person writes again. It returns when its servers were released.
func browserChat(t *testing.T, reply time.Duration, replies ...LLMCallResult) []time.Duration {
	t.Helper()
	f := newFakeRun()
	f.llm[parentTask] = turns(append([]LLMCallResult{
		calls(ToolCall{ID: "c1", Name: "search", Arguments: `{}`}), calls(complete("c2", "first answer")),
	}, replies...)...)
	env := newEnv(t, f)
	began := env.Now()
	var at []time.Duration
	env.OnActivity(api.ActivityReleaseTaskServers, mock.Anything, mock.Anything).Return(func(_ context.Context, req ReleaseTaskServersRequest) error {
		if req.TaskID != parentTask {
			t.Errorf("released task %q", req.TaskID)
		}
		at = append(at, env.Now().Sub(began).Round(time.Minute))
		return nil
	})
	if reply > 0 {
		env.RegisterDelayedCallback(func() { redeploy(f, env) }, reply)
	}
	env.ExecuteWorkflow(AgentExecutionWorkflow, sessionRequest())
	if res := result(t, env); !res.Success {
		t.Fatalf("result = %+v", res)
	}
	return at
}

// An answered chat stays open for the next message, but its MCP servers do
// not hold their memory that long: tasks that wait for room need it.
func TestAnAnsweredChatGivesItsServersBackWhileItWaits(t *testing.T) {
	if at := browserChat(t, 0); !slices.Equal(at, []time.Duration{idleServersGrace}) {
		t.Fatalf("released after %v, want once after %s", at, idleServersGrace)
	}
}

func TestAQuickReplyFindsTheChatsServersRunning(t *testing.T) {
	at := browserChat(t, time.Minute, calls(complete("c3", "second answer")))
	if !slices.Equal(at, []time.Duration{time.Minute + idleServersGrace}) {
		t.Fatalf("released after %v, want once, %s after the second answer", at, idleServersGrace)
	}
}

func TestATurnThatCallsAgainGivesItsServersBackAgain(t *testing.T) {
	at := browserChat(t, 10*time.Minute, calls(ToolCall{ID: "c3", Name: "search", Arguments: `{}`}), calls(complete("c4", "second answer")))
	if !slices.Equal(at, []time.Duration{idleServersGrace, 10*time.Minute + idleServersGrace}) {
		t.Fatalf("released after %v, want after each turn", at)
	}
}
