package sandboxcontract

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/workspace"
)

// ErrInvalidExecution is a command the execution policy refuses; its text says why.
var ErrInvalidExecution = errors.New("invalid sandbox execution request")

const (
	maxPathBytes              = 1024
	maxArtifactPaths          = 256
	maxArtifactPathBytesTotal = 16 * 1024
	maxOutputByteLimit        = 16 * 1024 * 1024
)

// ExecutionRequest is one command to run in the sandbox of a task.
type ExecutionRequest struct {
	WorkflowID  string
	TaskID      string
	WorkspaceID string
	Command     ExecuteRequest
}

// ExecutionPolicy admits a command and bounds how long it runs.
type ExecutionPolicy struct {
	DefaultTimeoutSeconds int
	MaxTimeoutSeconds     int
	CompletionGrace       time.Duration
}

// Admit fills in req's default timeout and validates it; the error is ErrInvalidExecution.
func (p ExecutionPolicy) Admit(req *ExecutionRequest) error {
	if req.Command.TimeoutSeconds == 0 {
		req.Command.TimeoutSeconds = p.DefaultTimeoutSeconds
	}
	if err := validateRequest(req, p.MaxTimeoutSeconds); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidExecution, err) //nolint:errorlint // one identity; the cause is detail
	}
	return nil
}

// RunFor is how long a started command may run before it is cut off: its timeout and
// the completion grace.
func (p ExecutionPolicy) RunFor(timeoutSeconds int) time.Duration {
	return time.Duration(timeoutSeconds)*time.Second + p.CompletionGrace
}

func validateRequest(req *ExecutionRequest, maxTimeoutSeconds int) error {
	if req.TaskID == "" || req.WorkspaceID == "" {
		return errors.New("task_id and workspace_id are required")
	}
	for name, value := range map[string]string{"workflow_id": req.WorkflowID, "task_id": req.TaskID, "workspace_id": req.WorkspaceID} {
		if err := validateOptionalIdentifier(name, value); err != nil {
			return err
		}
	}
	if err := validateCommand(req.Command, maxTimeoutSeconds); err != nil {
		return err
	}
	if req.Command.TaskID != "" || req.Command.WorkspaceID != "" || req.Command.WorkspaceManifestRef != nil || req.Command.WorkspaceHydration != nil {
		return errors.New("command workspace identity and hydration are activation-only")
	}
	if req.WorkflowID != "" && req.Command.WorkflowID != "" && req.WorkflowID != req.Command.WorkflowID {
		return errors.New("command workflow_id does not match execution workflow_id")
	}
	return nil
}

func validateCommand(command ExecuteRequest, maxTimeoutSeconds int) error {
	if command.CommandBody == "" {
		return errors.New("command_body is required")
	}
	if len(command.CommandBody) > MaxCommandBodyBytes || strings.ContainsRune(command.CommandBody, 0) {
		return fmt.Errorf("command_body exceeds %d bytes or contains NUL", MaxCommandBodyBytes)
	}
	if command.CommandPath != "" {
		commandPath, err := workspace.NormalizeRelativePath(command.CommandPath)
		if err != nil || len(commandPath) > maxPathBytes {
			return errors.New("command_path, when set, must be a valid bounded relative path")
		}
	}
	if err := validateOptionalIdentifier("command workflow_id", command.WorkflowID); err != nil {
		return err
	}
	if maxTimeoutSeconds <= 0 {
		return errors.New("sandbox maximum execution timeout is unavailable")
	}
	if command.TimeoutSeconds <= 0 || command.TimeoutSeconds > maxTimeoutSeconds {
		return fmt.Errorf("timeout_seconds must be between 1 and %d", maxTimeoutSeconds)
	}
	if command.StdoutMaxBytes < 0 || command.StdoutMaxBytes > maxOutputByteLimit ||
		command.StderrMaxBytes < 0 || command.StderrMaxBytes > maxOutputByteLimit {
		return fmt.Errorf("output capture limits must be between 0 and %d", maxOutputByteLimit)
	}
	if len(command.ArtifactPaths) > maxArtifactPaths {
		return fmt.Errorf("artifact_paths exceeds %d entries", maxArtifactPaths)
	}
	total := 0
	seen := make(map[string]struct{}, len(command.ArtifactPaths))
	for _, artifactPath := range command.ArtifactPaths {
		clean, err := workspace.NormalizeRelativePath(artifactPath)
		if err != nil || len(clean) > maxPathBytes {
			return errors.New("invalid bounded artifact_path")
		}
		total += len(clean)
		if total > maxArtifactPathBytesTotal {
			return errors.New("artifact_paths exceed total byte limit")
		}
		if _, exists := seen[clean]; exists {
			return fmt.Errorf("duplicate artifact_path %q", clean)
		}
		seen[clean] = struct{}{}
	}
	return nil
}

func validateOptionalIdentifier(name, value string) error {
	if value == "" {
		return nil
	}
	return workspace.ValidateIdentifier(name, value)
}
