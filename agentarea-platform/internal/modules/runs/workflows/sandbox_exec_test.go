package workflows

import (
	"context"
	"sync"
	"testing"
	"time"

	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/workflow"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
	sandboxapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
)

// sandboxQueue is the sandbox queue's worker as the agent workflow sees it.
type sandboxQueue struct {
	mu     sync.Mutex
	calls  []sandboxapi.ExecRequest
	queues []string
	answer func(n int) (sandboxapi.ExecResult, error)
}

func (q *sandboxQueue) exec(_ context.Context, req sandboxapi.ExecRequest) (sandboxapi.ExecResult, error) {
	q.mu.Lock()
	q.calls = append(q.calls, req)
	n := len(q.calls)
	q.mu.Unlock()
	return q.answer(n)
}

func exited(code int, out string) func(int) (sandboxapi.ExecResult, error) {
	return func(int) (sandboxapi.ExecResult, error) {
		return sandboxapi.ExecResult{Success: code == 0, Result: out, ExitCode: &code, Outcome: "exit", Attempt: 1}, nil
	}
}

func shellConfig() api.RunConfig {
	cfg := testConfig()
	cfg.Tools = append(cfg.Tools, api.ToolDefinition{Name: "bash", Description: "Run a command", Parameters: map[string]any{"type": "object"}})
	cfg.Bindings["bash"] = api.ToolBinding{Source: "code", Code: &api.CodeBinding{Namespace: domain.ShellToolset, Method: "bash"}}
	return cfg
}

func shellEnv(t *testing.T, f *fakeRun, q *sandboxQueue) *testsuite.TestWorkflowEnvironment {
	t.Helper()
	f.cfg = shellConfig()
	env := newEnv(t, f)
	env.RegisterActivityWithOptions(q.exec, activity.RegisterOptions{Name: sandboxapi.ActivitySandboxExec})
	env.SetOnActivityStartedListener(func(info *activity.Info, _ context.Context, _ converter.EncodedValues) {
		if info.ActivityType.Name == sandboxapi.ActivitySandboxExec {
			q.mu.Lock()
			q.queues = append(q.queues, info.TaskQueue)
			q.mu.Unlock()
		}
	})
	return env
}

func bash(id, args string) ToolCall { return ToolCall{ID: id, Name: "bash", Arguments: args} }

func TestAShellCommandRunsAsSandboxExecOnTheSandboxQueue(t *testing.T) {
	f := newFakeRun()
	f.llm[parentTask] = turns(calls(bash("c1", `{"command": "ls -la", "timeout_seconds": 5}`)), text("Done."))
	q := &sandboxQueue{answer: exited(2, "exit_code: 2\nstderr:\nno such file")}
	env := shellEnv(t, f, q)
	req := request(nil)
	req.WorkflowMetadata = map[string]any{"workspace_task_id": "parent-task", "project_id": "p1"}
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)
	if err := env.GetWorkflowError(); err != nil {
		t.Fatalf("workflow failed: %v", err)
	}
	if len(f.toolCalls) != 0 {
		t.Fatalf("the shell command also went to ExecuteTool: %+v", f.toolCalls)
	}
	if len(q.calls) != 1 || len(q.queues) != 1 || q.queues[0] != sandboxapi.QueueSandbox {
		t.Fatalf("SandboxExec calls %+v on queues %v", q.calls, q.queues)
	}
	got := q.calls[0]
	if got.WorkspaceID != "ws-1" || got.UserID != "user-1" || got.AgentID != "agent-1" || got.TaskID != parentTask ||
		got.FilesTaskID != "parent-task" || got.ProjectID != "p1" || got.Command != "ls -la" ||
		got.TimeoutSeconds == nil || *got.TimeoutSeconds != 5 {
		t.Fatalf("SandboxExec request %+v", got)
	}
	tools := f.messages(parentTask, "tool")
	if len(tools) != 1 || tools[0].Content != "Tool failed: exit_code: 2\nstderr:\nno such file" {
		t.Fatalf("tool messages %+v", tools)
	}
	results := f.eventData(parentTask, domain.EventToolResult)
	if len(results) != 1 || results[0]["success"] != false || results[0]["tool_name"] != "bash" {
		t.Fatalf("tool results %+v", results)
	}
}

// The gate's minimum is 1: a history from before it, whose shell commands ran through
// ExecuteTool, fails to replay instead of running a path that is gone.
func TestTheSandboxQueueGateSupportsNoHistoryFromBeforeIt(t *testing.T) {
	f := newFakeRun()
	f.llm[parentTask] = turns(calls(bash("c1", `{"command": "ls"}`)), text("Done."))
	q := &sandboxQueue{answer: exited(0, "a b")}
	env := shellEnv(t, f, q)
	env.OnGetVersion(versionSandboxExec, workflow.Version(1), workflow.Version(1)).Return(workflow.Version(1)).Once()
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))
	if err := env.GetWorkflowError(); err != nil {
		t.Fatalf("workflow failed: %v", err)
	}
	env.AssertExpectations(t)
	if len(q.calls) != 1 || len(f.toolCalls) != 0 {
		t.Fatalf("SandboxExec %+v, ExecuteTool %+v", q.calls, f.toolCalls)
	}
}

func TestOnlyAShellCommandGoesToTheSandboxQueue(t *testing.T) {
	f := newFakeRun()
	f.llm[parentTask] = turns(calls(ToolCall{ID: "c1", Name: "search", Arguments: `{}`}), text("Done."))
	q := &sandboxQueue{answer: exited(0, "never")}
	env := shellEnv(t, f, q)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))
	if err := env.GetWorkflowError(); err != nil {
		t.Fatalf("workflow failed: %v", err)
	}
	if len(q.calls) != 0 || len(f.toolCalls) != 1 {
		t.Fatalf("SandboxExec %+v, ExecuteTool %+v", q.calls, f.toolCalls)
	}
}

func waitsOutTheSandbox(t *testing.T, down func(n int) error) {
	t.Helper()
	f := newFakeRun()
	f.llm[parentTask] = turns(calls(bash("c1", `{"command": "ls"}`)), text("Done."))
	q := &sandboxQueue{}
	q.answer = func(n int) (sandboxapi.ExecResult, error) {
		if err := down(n); err != nil {
			return sandboxapi.ExecResult{}, err
		}
		return exited(0, "a b")(n)
	}
	env := shellEnv(t, f, q)
	f.cfg.OutageWait = api.OutageWait{RetryWindow: time.Minute, Backoff: []time.Duration{time.Minute}, Deadline: time.Hour}
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))
	if err := env.GetWorkflowError(); err != nil {
		t.Fatalf("workflow failed: %v", err)
	}
	contains(t, f.events(parentTask), domain.EventTaskAwaitingInfra, domain.EventTaskInfraRecovered)
	if awaiting := f.eventData(parentTask, domain.EventTaskAwaitingInfra); awaiting[0]["service"] != "Sandbox" {
		t.Fatalf("awaiting = %+v", awaiting[0])
	}
	tools := f.messages(parentTask, "tool")
	if len(tools) != 1 || tools[0].Content != "a b" {
		t.Fatalf("tool messages = %+v, want only the result", tools)
	}
}

func TestAShellCommandThatNeverStartedWaitsOutTheSandbox(t *testing.T) {
	waitsOutTheSandbox(t, func(n int) error {
		if n <= 4 {
			return temporal.NewApplicationError("the sandbox is unavailable right now, so the command did not run",
				sandboxapi.ErrTypeSandboxUnavailable, map[string]any{"service": "Sandbox"})
		}
		return nil
	})
}

func TestAShellCommandNoSandboxWorkerTookWaitsOutTheSandbox(t *testing.T) {
	waitsOutTheSandbox(t, func(n int) error {
		if n == 1 {
			return temporal.NewTimeoutError(enumspb.TIMEOUT_TYPE_SCHEDULE_TO_START, nil)
		}
		return nil
	})
}
