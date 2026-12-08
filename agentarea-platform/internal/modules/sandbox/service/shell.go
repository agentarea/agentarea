package service

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
)

func toolError(msg string) api.ToolOutcome {
	return api.ToolOutcome{Success: false, Result: "Error: " + msg, Error: msg, Outcome: "error"}
}

// pyExcText strips the Go error class prefix the api sentinels add.
func pyExcText(err error) string {
	msg := err.Error()
	for _, sentinel := range []error{api.ErrWorkspaceInvalid, api.ErrWorkspaceQuota} {
		if errors.Is(err, sentinel) {
			msg = strings.TrimPrefix(msg, sentinel.Error()+": ")
		}
	}
	return msg
}

// StageProject copies project projectID's files into the task's inputs/project; no
// project stages nothing.
func (w *Workspaces) StageProject(ctx context.Context, workspaceID, taskID, projectID string) error {
	if projectID == "" {
		return nil
	}
	if workspaceID == "" || taskID == "" {
		return errors.New("workspace_id and task_id are required")
	}
	if strings.Contains(projectID, "/") || projectID == "." || projectID == ".." {
		return errors.New("project_id is not a safe object prefix segment")
	}
	return w.ImportPrefix(ctx, workspaceID, taskID, "projects/"+projectID, "inputs/project", api.WriteOptions{})
}

// StageError is the bash tool's result when the task's inputs could not be staged.
func StageError(err error) api.ToolOutcome {
	return toolError("failed to prepare workspace: " + pyExcText(err))
}

// ShellOutcome is the bash tool's result for a command that exited with code.
func ShellOutcome(code int, stdout, stderr string) api.ToolOutcome {
	stdout = strings.ToValidUTF8(stdout, string(utf8.RuneError))
	stderr = strings.ToValidUTF8(stderr, string(utf8.RuneError))
	return api.ToolOutcome{Success: code == 0, Result: formatResult(code, stdout, stderr), ExitCode: &code, Outcome: "exit"}
}

// ToolError is the bash tool's result for a command the sandbox failed: msg is what the model reads.
func ToolError(msg string) api.ToolOutcome { return toolError(msg) }

func formatResult(code int, stdout, stderr string) string {
	stdout = strings.TrimRight(stdout, "\n")
	stderr = strings.TrimRight(stderr, "\n")
	if code == 0 && stderr == "" {
		if stdout == "" {
			return "(command produced no output)"
		}
		return stdout
	}
	parts := []string{"exit_code: " + strconv.Itoa(code)}
	if stdout != "" {
		parts = append(parts, "stdout:\n"+stdout)
	}
	if stderr != "" {
		parts = append(parts, "stderr:\n"+stderr)
	}
	return strings.Join(parts, "\n")
}
