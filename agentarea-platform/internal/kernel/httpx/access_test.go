package httpx

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// served is the log line of one request to h, nil for none.
func served(t *testing.T, h http.HandlerFunc, target string) map[string]any {
	t.Helper()
	var out bytes.Buffer
	r := httptest.NewRequest(http.MethodGet, target, nil)
	r.RemoteAddr = "10.42.0.9:5000"
	r.Header.Set("X-Forwarded-For", "8.8.8.8, 203.0.113.7")
	func() {
		defer func() { _ = recover() }()
		AuditContext(AccessLog(slog.New(slog.NewJSONHandler(&out, nil)), h)).ServeHTTP(httptest.NewRecorder(), r)
	}()
	if out.Len() == 0 {
		return nil
	}
	line := map[string]any{}
	if err := json.Unmarshal(out.Bytes(), &line); err != nil {
		t.Fatal(err)
	}
	return line
}

func TestAccessLogNamesWhoReadWhat(t *testing.T) {
	line := served(t, func(w http.ResponseWriter, r *http.Request) {
		NoteRoute(r.Context(), "/v1/workspaces/{workspace}/secrets/{id}")
		NoteActor(r.Context(), Actor{UserID: "u1", CredentialKind: "api_key", KeyID: "k1"})
		NoteActor(r.Context(), Actor{WorkspaceID: "w1"})
		_, _ = io.WriteString(w, "12345")
	}, "/v1/workspaces/acme/secrets/s1?token=SECRET&limit=2")
	for k, want := range map[string]any{
		"msg": LogRequest, "status": 200.0, "bytes_out": 5.0, "path": "/v1/workspaces/acme/secrets/s1", "query_names": "limit,token",
		"user_id": "u1", "workspace_id": "w1", "credential_kind": "api_key", "key_id": "k1", "source_ip": "203.0.113.7",
	} {
		if line[k] != want {
			t.Errorf("%s = %v, want %v", k, line[k], want)
		}
	}
	if raw, _ := json.Marshal(line); strings.Contains(string(raw), "SECRET") {
		t.Errorf("a query value is in the log: %s", raw)
	}
}

func TestAccessLogOfWhoeverIsNotAdmitted(t *testing.T) {
	line := served(t, func(w http.ResponseWriter, r *http.Request) {
		NoteRoute(r.Context(), "/webhooks/{token}")
		NoteRefused(r.Context(), "Invalid or expired API key")
		w.WriteHeader(http.StatusUnauthorized)
	}, "/webhooks/SECRET")
	if line["status"] != 401.0 || line["refused"] != "Invalid or expired API key" || line["path"] != nil || line["route"] != "/webhooks/{token}" {
		t.Errorf("refused: %v", line)
	}
	line = served(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) }, "/.env"+strings.Repeat("a", 500))
	if path, _ := line["path"].(string); !strings.HasPrefix(path, "/.env") || len(path) > maxLoggedPath+3 {
		t.Errorf("a scan's path: %v", line["path"])
	}
	if line = served(t, func(http.ResponseWriter, *http.Request) { panic("boom") }, "/v1/x"); line["status"] != 500.0 {
		t.Errorf("a panic: %v", line)
	}
	if line = served(t, func(http.ResponseWriter, *http.Request) {}, "/health"); line != nil {
		t.Errorf("a healthy probe is logged: %v", line)
	}
}

// The first hop is whatever the sender wrote, and was what the audit trail kept.
func TestClientIPIsTheHopOurProxyAppended(t *testing.T) {
	for _, c := range []struct{ peer, xff, want string }{
		{"10.42.0.9:1", "8.8.8.8, 203.0.113.7", "203.0.113.7"},
		{"10.42.0.9:1", "", "10.42.0.9"},
		{"10.42.0.9:1", "203.0.113.7, junk", "10.42.0.9"},
		{"198.51.100.4:1", "8.8.8.8", "198.51.100.4"},
	} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = c.peer
		if c.xff != "" {
			r.Header.Set("X-Forwarded-For", c.xff)
		}
		if got := ClientIP(r); got != c.want {
			t.Errorf("%s via %q = %s, want %s", c.peer, c.xff, got, c.want)
		}
	}
}
