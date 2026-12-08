package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/sandboxauth"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/sandboxcontract"
)

const testControlSecret = "sandbox-control-secret-for-tests-0123456789" // pragma: allowlist secret

func execRequest(t *testing.T, secret, workspaceID string, body map[string]any) *http.Request {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPost, "/sandbox/exec", bytes.NewReader(raw))
	task, _ := body["task_id"].(string)
	token, err := sandboxauth.Sign([]byte(secret), sandboxauth.ScopeExec, sandboxauth.Identity{WorkspaceID: workspaceID, TaskID: task},
		sandboxauth.BodySHA256(raw), time.Now().UTC(), time.Minute, "0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Authorization", "Bearer "+token)
	return r
}

func execBody(stdoutMax int) map[string]any {
	return map[string]any{"workspace_id": "ws-1", "task_id": "processor-p1", "command": map[string]any{
		"command_body": "jq .", "timeout_seconds": 2, "stdout_max_bytes": stdoutMax, "stderr_max_bytes": 4,
	}}
}

func serveExec(t *testing.T, exec Exec, r *http.Request) (int, map[string]any) {
	t.Helper()
	h, err := New(&controlRuntimeStub{}, exec, SandboxPolicy{}, Secrets{Control: testControlSecret}, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	h.Routes(mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func TestSandboxExecRunsTheCommandAndBoundsItsOutput(t *testing.T) {
	var got sandboxcontract.ExecutionRequest
	exec := func(_ context.Context, req sandboxcontract.ExecutionRequest) (*sandboxcontract.ExecuteResponse, error) {
		got = req
		return &sandboxcontract.ExecuteResponse{ExitCode: 3, Stdout: `{"ok":true}`, Stderr: "boom!"}, nil
	}
	code, out := serveExec(t, exec, execRequest(t, testControlSecret, "ws-1", execBody(6)))
	if code != http.StatusOK {
		t.Fatalf("status %d: %v", code, out)
	}
	if got.WorkspaceID != "ws-1" || got.TaskID != "processor-p1" || got.Command.CommandBody != "jq ." ||
		got.Command.TimeoutSeconds != 2 || got.Command.StdoutMaxBytes != 6 || got.Command.StderrMaxBytes != 4 {
		t.Fatalf("exec request %+v", got)
	}
	want := map[string]any{"exit_code": float64(3), "stdout": `{"ok":`, "stderr": "boom", "stdout_truncated": true, "stderr_truncated": true}
	for k, v := range want {
		if out[k] != v {
			t.Fatalf("%s = %v, want %v (%v)", k, out[k], v, out)
		}
	}
}

func TestSandboxExecRefusesAnUnsignedOrOtherWorkspaceRequest(t *testing.T) {
	ran := false
	exec := func(context.Context, sandboxcontract.ExecutionRequest) (*sandboxcontract.ExecuteResponse, error) {
		ran = true
		return &sandboxcontract.ExecuteResponse{}, nil
	}
	for name, r := range map[string]*http.Request{
		"other secret":    execRequest(t, strings.Repeat("x", 40), "ws-1", execBody(10)),
		"other workspace": execRequest(t, testControlSecret, "ws-2", execBody(10)),
		"unsigned":        httptest.NewRequest(http.MethodPost, "/sandbox/exec", strings.NewReader(`{}`)),
	} {
		if code, _ := serveExec(t, exec, r); code != http.StatusUnauthorized {
			t.Errorf("%s: status %d", name, code)
		}
	}
	if code, _ := serveExec(t, exec, execRequest(t, testControlSecret, "ws-1", execBody(0))); code != http.StatusBadRequest {
		t.Errorf("unbounded output: status %d", code)
	}
	if ran {
		t.Fatal("a refused request ran its command")
	}
}

func TestSandboxExecTellsANeverStartedCommandFromOneThatFailed(t *testing.T) {
	for err, want := range map[error]int{
		sandboxcontract.ErrInvalidExecution:        http.StatusBadRequest,
		sandboxcontract.ErrNotStarted:              http.StatusServiceUnavailable,
		errors.New("the sandbox died mid-command"): http.StatusBadGateway,
		context.DeadlineExceeded:                   http.StatusBadGateway,
	} {
		exec := func(context.Context, sandboxcontract.ExecutionRequest) (*sandboxcontract.ExecuteResponse, error) {
			return nil, err
		}
		if code, _ := serveExec(t, exec, execRequest(t, testControlSecret, "ws-1", execBody(10))); code != want {
			t.Errorf("%v: status %d, want %d", err, code, want)
		}
	}
}
