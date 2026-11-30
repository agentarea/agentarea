package service

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/sandboxcontrolauth"
)

// fileScope is the scope the sandbox role asks of a file-plane request.
func fileScope(method, path string) string {
	write := method == http.MethodPut || method == http.MethodPost
	switch {
	case strings.HasPrefix(path, "/sandbox/artifacts") && write:
		return sandboxcontrolauth.ScopeArtifactsWrite
	case strings.HasPrefix(path, "/sandbox/artifacts"):
		return sandboxcontrolauth.ScopeArtifactsRead
	case write:
		return sandboxcontrolauth.ScopeFilesWrite
	default:
		return sandboxcontrolauth.ScopeFilesRead
	}
}

// fileAuthorized verifies a request the way the sandbox role does: the task
// is the query's, or the JSON body's on a POST.
func fileAuthorized(r *http.Request) bool {
	var body []byte
	q := r.URL.Query()
	ws, task := q.Get("workspace_id"), q.Get("task_id")
	if r.Method == http.MethodPost {
		body, _ = io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(body))
		var v struct {
			WorkspaceID string `json:"workspace_id"`
			TaskID      string `json:"task_id"`
		}
		_ = json.Unmarshal(body, &v)
		ws, task = v.WorkspaceID, v.TaskID
	}
	return tokenValid(r.Header.Get("Authorization"), r.Method, r.URL.Path, q, ws, task, body)
}

func callAuthorized(c managerCall) bool {
	return tokenValid(c.auth, c.method, c.path, c.query, c.query.Get("workspace_id"), c.query.Get("task_id"), nil)
}

// tokenValid checks at newFixture's clock.
func tokenValid(authorization, method, path string, q url.Values, ws, task string, body []byte) bool {
	token, err := sandboxcontrolauth.BearerToken(authorization)
	return err == nil && sandboxcontrolauth.Verify(token, []byte(fileKey), fileScope(method, path),
		sandboxcontrolauth.Identity{WorkspaceID: ws, TaskID: task},
		sandboxcontrolauth.RequestSHA256(method, q, body), time.Date(2026, 11, 12, 9, 31, 0, 0, time.UTC)) == nil
}
