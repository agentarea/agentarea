package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/sandboxauth"
)

const session = "processor-p1"

// processorManager answers POST /sandbox/exec with answer once its token verifies, keeping
// the request body in sent.
func processorManager(t *testing.T, m *manager, sent *map[string]any, answer string) {
	m.handler = func(w http.ResponseWriter, r *http.Request) bool {
		if r.Method != http.MethodPost || r.URL.Path != "/sandbox/exec" {
			return false
		}
		raw, _ := io.ReadAll(r.Body)
		token, err := sandboxauth.BearerToken(r.Header.Get("Authorization"))
		if err == nil {
			err = sandboxauth.Verify(token, []byte(control), sandboxauth.ScopeExec, sandboxauth.Identity{WorkspaceID: wsID, TaskID: session},
				sandboxauth.BodySHA256(raw), time.Date(2026, 11, 12, 9, 31, 0, 0, time.UTC))
		}
		if err != nil {
			t.Errorf("token: %v", err)
			w.WriteHeader(http.StatusUnauthorized)
			return true
		}
		_ = json.Unmarshal(raw, sent)
		_, _ = io.WriteString(w, answer)
		return true
	}
}

func TestProcessorRunAnswersTheOutputAndStderrOnlyOnFailure(t *testing.T) {
	m := &manager{}
	f, _ := runtimeFixture(t, m)
	var sent map[string]any
	processorManager(t, m, &sent, `{"exit_code":0,"stdout":"{\"ok\":true}","stderr":"noise","stdout_truncated":true}`)

	run, err := f.svc.Processors().Run(context.Background(), wsID, session, "jq .", 1500*time.Millisecond, 65536)
	if err != nil {
		t.Fatal(err)
	}
	if run != (api.CodeRun{ExitCode: 0, Stdout: `{"ok":true}`, StdoutTruncated: true}) {
		t.Fatalf("run = %+v", run)
	}
	cmd, _ := sent["command"].(map[string]any)
	if sent["workspace_id"] != wsID || sent["task_id"] != session || cmd["command_body"] != "jq ." ||
		cmd["timeout_seconds"] != float64(2) || cmd["stdout_max_bytes"] != float64(65536) || cmd["stderr_max_bytes"] != float64(4096) {
		t.Fatalf("sent = %v", sent)
	}
	if _, has := cmd["workflow_id"]; has {
		t.Fatalf("a processor run names no workflow: %v", cmd)
	}

	processorManager(t, m, &sent, `{"exit_code":3,"stdout":"","stderr":"boom"}`)
	run, err = f.svc.Processors().Run(context.Background(), wsID, session, "false", time.Second, 10)
	if err != nil || run.ExitCode != 3 || run.Stderr != "boom" {
		t.Fatalf("failed run = %+v %v", run, err)
	}
}

func TestProcessorRunFailuresAreUnavailable(t *testing.T) {
	for status, body := range map[int]string{
		http.StatusServiceUnavailable: `{"error":"sandbox_unavailable"}`,
		http.StatusBadGateway:         `{"error":"exec_failed"}`,
		http.StatusOK:                 `not json`,
	} {
		m := &manager{handler: func(w http.ResponseWriter, _ *http.Request) bool {
			w.WriteHeader(status)
			_, _ = io.WriteString(w, body)
			return true
		}}
		f, _ := runtimeFixture(t, m)
		_, err := f.svc.Processors().Run(context.Background(), wsID, session, "ls", time.Second, 10)
		if !errors.Is(err, api.ErrProcessorUnavailable) {
			t.Fatalf("%d %s: %v", status, body, err)
		}
	}
	bare := newFixture(t, Deps{})
	if _, err := bare.svc.Processors().Run(context.Background(), wsID, session, "ls", time.Second, 10); !errors.Is(err, api.ErrProcessorUnavailable) {
		t.Fatalf("no manager: %v", err)
	}
	short := newFixture(t, Deps{Manager: Manager{URL: "http://manager", ControlSecret: strings.Repeat("x", 8)}})
	if _, err := short.svc.Processors().Run(context.Background(), wsID, session, "ls", time.Second, 10); !errors.Is(err, api.ErrProcessorUnavailable) {
		t.Fatalf("short control secret: %v", err)
	}
}
