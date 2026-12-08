package sandboxcontract

import (
	"errors"
	"testing"
	"time"
)

func TestAdmitFillsTheDefaultTimeoutAndRefusesWhatThePolicyForbids(t *testing.T) {
	policy := ExecutionPolicy{DefaultTimeoutSeconds: 120, MaxTimeoutSeconds: 1800, CompletionGrace: time.Minute}
	req := ExecutionRequest{WorkspaceID: "ws-1", TaskID: "task-1", Command: ExecuteRequest{CommandBody: "ls"}}
	if err := policy.Admit(&req); err != nil || req.Command.TimeoutSeconds != 120 {
		t.Fatalf("admit = %v, timeout %d", err, req.Command.TimeoutSeconds)
	}
	if got := policy.RunFor(req.Command.TimeoutSeconds); got != 3*time.Minute {
		t.Fatalf("run for %s", got)
	}
	for name, bad := range map[string]ExecutionRequest{
		"no task":       {WorkspaceID: "ws-1", Command: ExecuteRequest{CommandBody: "ls"}},
		"no command":    {WorkspaceID: "ws-1", TaskID: "task-1"},
		"over the max":  {WorkspaceID: "ws-1", TaskID: "task-1", Command: ExecuteRequest{CommandBody: "ls", TimeoutSeconds: 1801}},
		"command task":  {WorkspaceID: "ws-1", TaskID: "task-1", Command: ExecuteRequest{CommandBody: "ls", TaskID: "task-2"}},
		"output limit":  {WorkspaceID: "ws-1", TaskID: "task-1", Command: ExecuteRequest{CommandBody: "ls", StdoutMaxBytes: -1}},
		"workflow":      {WorkspaceID: "ws-1", TaskID: "task-1", WorkflowID: "wf-1", Command: ExecuteRequest{CommandBody: "ls", WorkflowID: "wf-2"}},
		"bad workspace": {WorkspaceID: "ws/1", TaskID: "task-1", Command: ExecuteRequest{CommandBody: "ls"}},
	} {
		if err := policy.Admit(&bad); !errors.Is(err, ErrInvalidExecution) {
			t.Errorf("%s: admit = %v", name, err)
		}
	}
}
