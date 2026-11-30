package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/artifactstore"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/sandboxcontrolauth"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/sandboxruntime"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/warmpool"
)

type sandboxArtifactStore interface {
	PublishStream(context.Context, string, string, string, string, io.Reader, int64) (artifactstore.Artifact, error)
	List(context.Context, string, string) ([]artifactstore.Artifact, error)
	Open(context.Context, string, string, string) (artifactstore.Artifact, io.ReadCloser, error)
}

type publishSandboxArtifactRequest struct {
	WorkspaceID string `json:"workspace_id"`
	TaskID      string `json:"task_id"`
	Path        string `json:"path"`
	ContentType string `json:"content_type,omitempty"`
}

func (h *Handler) SetSandboxArtifactStore(store sandboxArtifactStore) {
	h.sandboxArtifacts = store
}

func (h *Handler) sandboxArtifactsCollection(c *reqctx) {
	switch c.Request.Method {
	case http.MethodPost:
		h.publishSandboxArtifact(c)
	case http.MethodPut:
		h.uploadSandboxArtifact(c)
	case http.MethodGet:
		h.listSandboxArtifacts(c)
	default:
		c.JSON(http.StatusMethodNotAllowed, jsonObject{"error": "method_not_allowed"})
	}
}

func (h *Handler) publishSandboxArtifact(c *reqctx) {
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.JSON(http.StatusBadRequest, jsonObject{"error": "invalid_request", "message": err.Error()})
		return
	}
	var req publishSandboxArtifactRequest
	if err := json.Unmarshal(body, &req); err != nil {
		c.JSON(http.StatusBadRequest, jsonObject{"error": "invalid_request", "message": err.Error()})
		return
	}
	if !h.requireSandboxFileAuthorization(c, sandboxcontrolauth.ScopeArtifactsWrite, req.WorkspaceID, req.TaskID, body) {
		return
	}
	if h.sandboxArtifacts == nil {
		c.JSON(http.StatusServiceUnavailable, jsonObject{"error": "artifact_store_unavailable"})
		return
	}
	if req.WorkspaceID == "" || req.TaskID == "" || req.Path == "" {
		c.JSON(http.StatusBadRequest, jsonObject{"error": "invalid_request", "message": "workspace_id, task_id and path are required"})
		return
	}
	file, err := h.sandboxRuntime.OpenWorkspaceFile(c.Request.Context(), sandboxruntime.WorkspaceFileRead{
		WorkspaceFileDemand: sandboxruntime.WorkspaceFileDemand{
			WorkspaceID: req.WorkspaceID,
			TaskID:      req.TaskID,
			Ensure:      false,
		},
		Path: req.Path,
	})
	if err != nil {
		if errors.Is(err, sandboxruntime.ErrSessionNotFound) || errors.Is(err, warmpool.ErrTaskPodNotFound) || errors.Is(err, warmpool.ErrTaskWorkspaceGone) {
			c.JSON(http.StatusGone, jsonObject{"error": "sandbox_expired"})
			return
		}
		if errors.Is(err, warmpool.ErrFileNotFound) {
			c.JSON(http.StatusNotFound, jsonObject{"error": "file_not_found"})
			return
		}
		c.JSON(http.StatusBadGateway, jsonObject{"error": "file_read_failed", "message": err.Error()})
		return
	}
	defer func() { _ = file.Content.Close() }()
	artifact, err := h.sandboxArtifacts.PublishStream(c.Request.Context(), req.WorkspaceID, req.TaskID, req.Path, req.ContentType, file.Content, file.Size)
	if err != nil {
		if errors.Is(err, artifactstore.ErrArtifactQuotaExceeded) {
			c.JSON(http.StatusRequestEntityTooLarge, jsonObject{"error": "artifact_quota_exceeded", "message": err.Error()})
			return
		}
		c.JSON(http.StatusBadGateway, jsonObject{"error": "artifact_publish_failed", "message": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, artifact)
}

// uploadSandboxArtifact publishes the request body, a file made outside any
// sandbox (a runner's), as the task's artifact at path. An upload declares no
// media type.
func (h *Handler) uploadSandboxArtifact(c *reqctx) {
	workspaceID, taskID, filePath := c.Query("workspace_id"), c.Query("task_id"), c.Query("path")
	if !h.requireSandboxFileAuthorization(c, sandboxcontrolauth.ScopeArtifactsWrite, workspaceID, taskID, nil) {
		return
	}
	if h.sandboxArtifacts == nil {
		c.JSON(http.StatusServiceUnavailable, jsonObject{"error": "artifact_store_unavailable"})
		return
	}
	if workspaceID == "" || taskID == "" || filePath == "" {
		c.JSON(http.StatusBadRequest, jsonObject{"error": "invalid_request", "message": "workspace_id, task_id and path are required"})
		return
	}
	if c.Request.ContentLength < 0 {
		c.JSON(http.StatusLengthRequired, jsonObject{"error": "invalid_request", "message": "Content-Length is required"})
		return
	}
	artifact, err := h.sandboxArtifacts.PublishStream(c.Request.Context(), workspaceID, taskID, filePath, "", c.Request.Body, c.Request.ContentLength)
	if err != nil {
		if errors.Is(err, artifactstore.ErrArtifactQuotaExceeded) {
			c.JSON(http.StatusRequestEntityTooLarge, jsonObject{"error": "artifact_quota_exceeded", "message": err.Error()})
			return
		}
		h.logger.Error("artifact upload failed", "task_id", taskID, "error", err)
		c.JSON(http.StatusBadGateway, jsonObject{"error": "artifact_publish_failed", "message": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, artifact)
}

func (h *Handler) listSandboxArtifacts(c *reqctx) {
	workspaceID := c.Query("workspace_id")
	taskID := c.Query("task_id")
	if !h.requireSandboxFileAuthorization(c, sandboxcontrolauth.ScopeArtifactsRead, workspaceID, taskID, nil) {
		return
	}
	if h.sandboxArtifacts == nil {
		c.JSON(http.StatusServiceUnavailable, jsonObject{"error": "artifact_store_unavailable"})
		return
	}
	if workspaceID == "" || taskID == "" {
		c.JSON(http.StatusBadRequest, jsonObject{"error": "workspace_id and task_id are required"})
		return
	}
	items, err := h.sandboxArtifacts.List(c.Request.Context(), workspaceID, taskID)
	if err != nil {
		c.JSON(http.StatusBadGateway, jsonObject{"error": "artifact_list_failed", "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, jsonObject{"items": items})
}

func (h *Handler) getSandboxArtifact(c *reqctx) {
	workspaceID := c.Query("workspace_id")
	taskID := c.Query("task_id")
	if !h.requireSandboxFileAuthorization(c, sandboxcontrolauth.ScopeArtifactsRead, workspaceID, taskID, nil) {
		return
	}
	if h.sandboxArtifacts == nil {
		c.JSON(http.StatusServiceUnavailable, jsonObject{"error": "artifact_store_unavailable"})
		return
	}
	artifact, content, err := h.sandboxArtifacts.Open(c.Request.Context(), workspaceID, taskID, c.Param("id"))
	if errors.Is(err, artifactstore.ErrArtifactNotFound) {
		c.JSON(http.StatusNotFound, jsonObject{"error": "artifact_not_found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusBadGateway, jsonObject{"error": "artifact_read_failed", "message": err.Error()})
		return
	}
	defer func() { _ = content.Close() }()
	verified, err := stageVerifiedArtifact(content, artifact.Size)
	if err != nil {
		c.JSON(http.StatusBadGateway, jsonObject{"error": "artifact_read_failed", "message": err.Error()})
		return
	}
	defer func() {
		name := verified.Name()
		_ = verified.Close()
		_ = os.Remove(name)
	}()
	contentType := artifact.ContentType
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	c.Header("Content-Type", contentType)
	c.Header("Content-Length", strconv.FormatInt(artifact.Size, 10))
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename=%q`, artifact.Name))
	c.DataFromReader(http.StatusOK, artifact.Size, contentType, verified, nil)
}

// stageVerifiedArtifact finishes the store's size and checksum verification
// before the HTTP response is committed. Streaming an EOF-verifying reader
// directly would allow a client to receive corrupt bytes under a 200 status.
func stageVerifiedArtifact(source io.Reader, expectedSize int64) (_ *os.File, resultErr error) {
	if expectedSize < 0 {
		return nil, fmt.Errorf("artifact has invalid size")
	}
	temp, err := os.CreateTemp("", "agentarea-artifact-download-*")
	if err != nil {
		return nil, fmt.Errorf("create verified artifact spool: %w", err)
	}
	defer func() {
		if resultErr != nil {
			name := temp.Name()
			_ = temp.Close()
			_ = os.Remove(name)
		}
	}()

	written, err := io.Copy(temp, io.LimitReader(source, expectedSize+1))
	if err != nil {
		return nil, fmt.Errorf("verify artifact body: %w", err)
	}
	if written != expectedSize {
		return nil, fmt.Errorf("artifact body size mismatch: got %d, expected %d", written, expectedSize)
	}
	if _, err := temp.Seek(0, io.SeekStart); err != nil {
		return nil, fmt.Errorf("rewind verified artifact spool: %w", err)
	}
	return temp, nil
}
