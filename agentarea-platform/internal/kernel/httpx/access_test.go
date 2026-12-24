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

func TestAccessLogNamesWhoAndHowMuch(t *testing.T) {
	line := served(t, func(w http.ResponseWriter, r *http.Request) {
		NoteActor(r.Context(), Actor{UserID: "u1", CredentialKind: "api_key", KeyID: "k1"})
		NoteActor(r.Context(), Actor{WorkspaceID: "w1"})
		_, _ = io.WriteString(w, "12345")
	}, "/v1/x?token=SECRET&limit=2&limit=3&SECRETBARE&SECRET-SECRET-SECRET-SECRET-SECRET-SECRET=1")
	for k, want := range map[string]any{
		"msg": LogRequest, "status": 200.0, "bytes_out": 5.0, "query_names": "limit,token",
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

func TestAccessLogSkipsOnlyHealthyProbes(t *testing.T) {
	for _, path := range probePaths() {
		if line := served(t, func(http.ResponseWriter, *http.Request) {}, path); line != nil {
			t.Errorf("a healthy probe is logged: %v", line)
		}
		if line := served(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }, path); line["status"] != 503.0 {
			t.Errorf("a failing probe is not logged: %v", line)
		}
	}
	if line := served(t, func(http.ResponseWriter, *http.Request) { panic("boom") }, "/v1/x"); line["status"] != 500.0 {
		t.Errorf("a panic: %v", line)
	}
}

// audit_events.request_id holds 255 characters: a longer one failed the insert,
// and with it hid what its sender did.
func TestAuditContextKeepsNothingTheTrailCannotStore(t *testing.T) {
	for given, kept := range map[string]bool{"abc-123": true, strings.Repeat("a", 300): false, "a b": false, "": false} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("X-Request-Id", given)
		r.Header.Set("User-Agent", strings.Repeat("я", 5000))
		AuditContext(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			a, _ := AuditFrom(r.Context())
			if (a.RequestID == given) != kept || a.RequestID == "" || len(a.UserAgent) > maxLoggedValue+3 {
				t.Errorf("%.20q: kept %.20q, a user agent of %d bytes", given, a.RequestID, len(a.UserAgent))
			}
		})).ServeHTTP(httptest.NewRecorder(), r)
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
