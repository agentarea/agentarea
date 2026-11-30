package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/sandboxcontrolauth"
)

var testFileSecret = strings.Repeat("f", 40)

// signFileRequest signs r the way the platform does; a request without a
// workspace or task stays unsigned.
func signFileRequest(t *testing.T, r *http.Request, now time.Time) {
	t.Helper()
	q := r.URL.Query()
	identity := sandboxcontrolauth.Identity{WorkspaceID: q.Get("workspace_id"), TaskID: q.Get("task_id")}
	var body []byte
	if r.Header.Get("Content-Type") == "application/json" {
		body, _ = io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(body))
		var v struct {
			WorkspaceID string `json:"workspace_id"`
			TaskID      string `json:"task_id"`
		}
		if err := json.Unmarshal(body, &v); err != nil {
			t.Fatal(err)
		}
		identity = sandboxcontrolauth.Identity{WorkspaceID: v.WorkspaceID, TaskID: v.TaskID}
	}
	if identity.WorkspaceID == "" || identity.TaskID == "" {
		return
	}
	token, err := sandboxcontrolauth.Sign([]byte(testFileSecret), fileScopeOf(r), identity,
		sandboxcontrolauth.RequestSHA256(r.Method, q, body), now, sandboxcontrolauth.DefaultTokenTTL, "0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Authorization", "Bearer "+token)
}

func fileScopeOf(r *http.Request) string {
	write := r.Method == http.MethodPut || r.Method == http.MethodPost
	switch {
	case strings.HasPrefix(r.URL.Path, "/sandbox/artifacts") && write:
		return sandboxcontrolauth.ScopeArtifactsWrite
	case strings.HasPrefix(r.URL.Path, "/sandbox/artifacts"):
		return sandboxcontrolauth.ScopeArtifactsRead
	case write:
		return sandboxcontrolauth.ScopeFilesWrite
	default:
		return sandboxcontrolauth.ScopeFilesRead
	}
}

func TestSandboxFileTokenIsBoundToItsRequest(t *testing.T) {
	const target = "/sandbox/files?workspace_id=workspace-1&task_id=task-1&path=input.txt"
	read := func(tamper func(*http.Request)) int {
		runtime := &retiringSandboxRuntime{}
		handler := &Handler{secrets: Secrets{File: testFileSecret}, logger: slog.Default(), sandboxRuntime: runtime}
		recorder := httptest.NewRecorder()
		c := &reqctx{Writer: recorder, Request: httptest.NewRequest(http.MethodGet, target, nil)}
		tamper(c.Request)
		handler.sandboxFiles(c)
		if recorder.Code == http.StatusUnauthorized && runtime.fileRead != nil {
			t.Fatal("the runtime was reached before authorization")
		}
		return recorder.Code
	}
	signedAs := func(signTarget string, now time.Time) func(*http.Request) {
		return func(r *http.Request) {
			signed := httptest.NewRequest(http.MethodGet, signTarget, nil)
			signFileRequest(t, signed, now)
			r.Header.Set("Authorization", signed.Header.Get("Authorization"))
		}
	}

	for name, test := range map[string]struct {
		tamper func(*http.Request)
		want   int
	}{
		"signed for this request": {signedAs(target, time.Now()), http.StatusOK},
		"the static secret":       {func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+testFileSecret) }, http.StatusUnauthorized},
		"another task":            {signedAs("/sandbox/files?workspace_id=workspace-1&task_id=task-2&path=input.txt", time.Now()), http.StatusUnauthorized},
		"another workspace":       {signedAs("/sandbox/files?workspace_id=workspace-2&task_id=task-1&path=input.txt", time.Now()), http.StatusUnauthorized},
		"another path":            {signedAs("/sandbox/files?workspace_id=workspace-1&task_id=task-1&path=secret.txt", time.Now()), http.StatusUnauthorized},
		"another scope":           {signedAs("/sandbox/artifacts?workspace_id=workspace-1&task_id=task-1&path=input.txt", time.Now()), http.StatusUnauthorized},
		"expired":                 {signedAs(target, time.Now().Add(-sandboxcontrolauth.DefaultTokenTTL-time.Second)), http.StatusUnauthorized},
	} {
		if got := read(test.tamper); got != test.want {
			t.Errorf("%s: status = %d, want %d", name, got, test.want)
		}
	}
}

func TestSandboxFileTokenCoversTheBody(t *testing.T) {
	runtime := &retiringSandboxRuntime{}
	handler := &Handler{secrets: Secrets{File: testFileSecret}, logger: slog.Default(), sandboxRuntime: runtime}
	recorder := httptest.NewRecorder()
	c := &reqctx{Writer: recorder}
	c.Request = httptest.NewRequest(http.MethodPut, "/sandbox/files",
		strings.NewReader(`{"workspace_id":"workspace-1","task_id":"task-1","path":"input.txt","content_base64":"aGVsbG8="}`))
	c.Request.Header.Set("Content-Type", "application/json")
	signFileRequest(t, c.Request, time.Now())
	c.Request.Body = io.NopCloser(strings.NewReader(`{"workspace_id":"workspace-1","task_id":"task-1","path":"other.txt","content_base64":"aGVsbG8="}`))

	handler.sandboxFiles(c)

	if recorder.Code != http.StatusUnauthorized || runtime.filePut != nil {
		t.Fatalf("a changed body: status = %d, put = %+v", recorder.Code, runtime.filePut)
	}
}
