package api

import "time"

// ActivitySandboxExec runs one shell command of an agent's run in its task's sandbox
// (ADR-0067). It is scheduled on QueueSandbox, which the mcp role alone polls.
const (
	ActivitySandboxExec = "SandboxExec"
	QueueSandbox        = "sandbox"
	// ErrTypeSandboxUnavailable is the retryable failure of a command that never started.
	ErrTypeSandboxUnavailable = "SandboxUnavailable"
)

// ExecRequest is the SandboxExec activity's input.
type ExecRequest struct {
	WorkspaceID string `json:"workspace_id"`
	UserID      string `json:"user_id"`
	AgentID     string `json:"agent_id"`
	// TaskID is the run's task; FilesTaskID the task whose sandbox and files the command
	// works on (a subtask works on its parent's).
	TaskID         string `json:"task_id"`
	FilesTaskID    string `json:"files_task_id"`
	Command        string `json:"command"`
	TimeoutSeconds *int   `json:"timeout_seconds"`
	// ProjectID is the run's project, whose files are staged under inputs/project.
	ProjectID string `json:"project_id"`
}

// ExecResult is the bash tool's answer, as ToolOutcome, plus how long the attempt that
// gave it took and its number.
type ExecResult struct {
	Success  bool          `json:"success"`
	Result   string        `json:"result"`
	Error    string        `json:"error"`
	ExitCode *int          `json:"exit_code"`
	Outcome  string        `json:"outcome"`
	Duration time.Duration `json:"duration"`
	Attempt  int           `json:"attempt"`
}
