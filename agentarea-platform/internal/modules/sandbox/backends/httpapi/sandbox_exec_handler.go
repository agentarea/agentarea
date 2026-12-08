package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/sandboxauth"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/sandboxcontract"
)

const maxSandboxExecBodyBytes = int64(sandboxcontract.MaxCommandBodyBytes + 64*1024)

// sandboxExecRequest is POST /sandbox/exec: one command in the sandbox of a task. Both
// output limits are required, since the output comes back in the response.
type sandboxExecRequest struct {
	WorkspaceID string                         `json:"workspace_id"`
	TaskID      string                         `json:"task_id"`
	Command     sandboxcontract.ExecuteRequest `json:"command"`
}

// sandboxExecResponse is the command's exit code and output, each stream cut at its limit.
type sandboxExecResponse struct {
	ExitCode        int    `json:"exit_code"`
	Stdout          string `json:"stdout"`
	Stderr          string `json:"stderr"`
	StdoutTruncated bool   `json:"stdout_truncated"`
	StderrTruncated bool   `json:"stderr_truncated"`
}

// sandboxExec runs a stream processor's short command in the request, outside any workflow:
// 200 with its exit code and output, 400 for a command the policy refuses, 503 when the
// sandbox did not start it, 502 when it failed after it started.
func (h *Handler) sandboxExec(c *reqctx) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxSandboxExecBodyBytes)
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.JSON(http.StatusBadRequest, jsonObject{"error": "invalid_request", "message": "sandbox exec request body is invalid or too large"})
		return
	}
	var req sandboxExecRequest
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		c.JSON(http.StatusBadRequest, jsonObject{"error": "invalid_request", "message": err.Error()})
		return
	}
	token, err := sandboxauth.BearerToken(c.GetHeader("Authorization"))
	if err == nil {
		err = sandboxauth.Verify(token, []byte(h.secrets.Control), sandboxauth.ScopeExec,
			sandboxauth.Identity{WorkspaceID: req.WorkspaceID, TaskID: req.TaskID}, sandboxauth.BodySHA256(body), time.Now().UTC())
	}
	if err != nil {
		c.JSON(http.StatusUnauthorized, jsonObject{"error": "unauthorized", "message": "valid workspace-scoped sandbox control authorization is required"})
		return
	}
	if req.Command.StdoutMaxBytes <= 0 || req.Command.StderrMaxBytes <= 0 {
		c.JSON(http.StatusBadRequest, jsonObject{"error": "invalid_request", "message": "command.stdout_max_bytes and command.stderr_max_bytes are required"})
		return
	}
	res, err := h.exec(c.Request.Context(), sandboxcontract.ExecutionRequest{WorkspaceID: req.WorkspaceID, TaskID: req.TaskID, Command: req.Command})
	switch {
	case errors.Is(err, sandboxcontract.ErrInvalidExecution):
		c.JSON(http.StatusBadRequest, jsonObject{"error": "invalid_request", "message": err.Error()})
		return
	case errors.Is(err, sandboxcontract.ErrNotStarted):
		h.logger.Warn("the sandbox did not start a processor's command", "task_id", req.TaskID, "error", err)
		c.JSON(http.StatusServiceUnavailable, jsonObject{"error": "sandbox_unavailable", "message": err.Error()})
		return
	case err != nil:
		h.logger.Error("a processor's command failed", "task_id", req.TaskID, "error", err)
		c.JSON(http.StatusBadGateway, jsonObject{"error": "exec_failed", "message": err.Error()})
		return
	}
	out := sandboxExecResponse{ExitCode: res.ExitCode, StdoutTruncated: res.StdoutTruncated, StderrTruncated: res.StderrTruncated}
	out.Stdout, out.StdoutTruncated = bounded(res.Stdout, req.Command.StdoutMaxBytes, out.StdoutTruncated)
	out.Stderr, out.StderrTruncated = bounded(res.Stderr, req.Command.StderrMaxBytes, out.StderrTruncated)
	c.JSON(http.StatusOK, out)
}

// bounded is s cut at limit bytes, and whether it was cut here or before.
func bounded(s string, limit int64, truncated bool) (string, bool) {
	if int64(len(s)) > limit {
		return s[:limit], true
	}
	return s, truncated
}
