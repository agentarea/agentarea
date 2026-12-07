package sandboxruntime

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	opensandbox "github.com/alibaba/OpenSandbox/sdks/sandbox/go"
)

var (
	_ Pauser = (*E2BProvider)(nil)
	_ Pauser = (*OpenSandboxProvider)(nil)
)

func TestE2BPausesThroughItsLifecycleAPI(t *testing.T) {
	for _, tc := range []struct {
		name     string
		status   int
		wantErr  bool
		notFound bool
	}{
		{"paused", http.StatusNoContent, false, false},
		{"already paused", http.StatusConflict, false, false},
		{"busy snapshotting", http.StatusServiceUnavailable, true, false},
		{"gone", http.StatusNotFound, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls = append(calls, r.Method+" "+r.URL.Path)
				w.WriteHeader(tc.status)
			}))
			defer server.Close()
			provider, err := NewE2BProvider(testE2BConfig("e2b", server.URL), http.DefaultTransport)
			if err != nil {
				t.Fatal(err)
			}

			err = provider.Pause(context.Background(), &Session{ID: "sbx-1"}, time.Hour)
			if (err != nil) != tc.wantErr || errors.Is(err, ErrSessionNotFound) != tc.notFound {
				t.Fatalf("pause answered %d = %v", tc.status, err)
			}
			if len(calls) != 1 || calls[0] != "POST /sandboxes/sbx-1/pause" {
				t.Fatalf("calls %v", calls)
			}
		})
	}
}

func TestE2BResumesByConnectingWithTheLease(t *testing.T) {
	for _, tc := range []struct {
		name     string
		status   int
		wantErr  bool
		notFound bool
	}{
		{"resumed", http.StatusCreated, false, false},
		{"already running", http.StatusOK, false, false},
		{"snapshot unusable", http.StatusConflict, true, false},
		{"gone", http.StatusNotFound, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var body map[string]int
			var path string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				path = r.Method + " " + r.URL.Path
				_ = json.NewDecoder(r.Body).Decode(&body)
				w.WriteHeader(tc.status)
				if tc.status < 300 {
					_, _ = io.WriteString(w, `{"sandboxID":"sbx-1","templateID":"t","clientID":"c","envdVersion":"0.2.0","envdAccessToken":"fresh-token"}`)
				}
			}))
			defer server.Close()
			provider, err := NewE2BProvider(testE2BConfig("e2b", server.URL), http.DefaultTransport)
			if err != nil {
				t.Fatal(err)
			}
			session := &Session{ID: "sbx-1", Data: map[string]string{"envd_access_token": "old-token"}}

			err = provider.Resume(context.Background(), session, 17*time.Minute)
			if (err != nil) != tc.wantErr || errors.Is(err, ErrSessionNotFound) != tc.notFound {
				t.Fatalf("connect answered %d = %v", tc.status, err)
			}
			if path != "POST /sandboxes/sbx-1/connect" || body["timeout"] != 17*60 {
				t.Fatalf("request %s %v, want a connect with the lease as its timeout", path, body)
			}
			if !tc.wantErr && session.Data["envd_access_token"] != "fresh-token" {
				t.Fatalf("envd token %q, want the one the connect returned", session.Data["envd_access_token"])
			}
		})
	}
}

// openSandboxLifecycle is an OpenSandbox server whose one sandbox moves through the states
// a pause and a resume pass through.
type openSandboxLifecycle struct {
	mu       sync.Mutex
	states   []opensandbox.SandboxState
	calls    []string
	expires  time.Time
	pauseErr int
}

func (s *openSandboxLifecycle) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, r.Method+" "+r.URL.Path)
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/v1/sandboxes/osb-1":
		state := s.states[0]
		if len(s.states) > 1 {
			s.states = s.states[1:]
		}
		_ = json.NewEncoder(w).Encode(opensandbox.SandboxInfo{ID: "osb-1", Status: opensandbox.SandboxStatus{State: state}})
	case r.Method == http.MethodPost && r.URL.Path == "/v1/sandboxes/osb-1/pause":
		if s.pauseErr != 0 {
			http.Error(w, "pause is not supported by this runtime", s.pauseErr)
			return
		}
		w.WriteHeader(http.StatusAccepted)
	case r.Method == http.MethodPost && r.URL.Path == "/v1/sandboxes/osb-1/resume":
		w.WriteHeader(http.StatusAccepted)
	case r.Method == http.MethodPost && r.URL.Path == "/v1/sandboxes/osb-1/renew-expiration":
		var req opensandbox.RenewExpirationRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		s.expires = req.ExpiresAt
		_ = json.NewEncoder(w).Encode(opensandbox.RenewExpirationResponse(req))
	default:
		http.Error(w, "unexpected "+r.Method+" "+r.URL.Path, http.StatusNotFound)
	}
}

func (s *openSandboxLifecycle) posts() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, call := range s.calls {
		if call[:4] == "POST" {
			out = append(out, call)
		}
	}
	return out
}

func TestOpenSandboxPauseWaitsForPausedThenKeepsItForThePause(t *testing.T) {
	server := &openSandboxLifecycle{states: []opensandbox.SandboxState{
		opensandbox.StateRunning, opensandbox.StatePausing, opensandbox.StatePaused,
	}}
	httpServer := httptest.NewServer(server)
	defer httpServer.Close()
	provider := newTestOpenSandboxProvider(t, opensandbox.ConnectionConfig{Domain: httpServer.URL})
	provider.statePoll = time.Millisecond

	if err := provider.Pause(context.Background(), &Session{ID: "osb-1"}, time.Hour); err != nil {
		t.Fatal(err)
	}
	want := []string{"POST /v1/sandboxes/osb-1/pause", "POST /v1/sandboxes/osb-1/renew-expiration"}
	if got := server.posts(); len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("posts %v, want %v: the expiry moves only once the sandbox is paused", got, want)
	}
	if time.Until(server.expires) < 59*time.Minute {
		t.Fatalf("expires %v, want the pause kept for an hour", server.expires)
	}
}

func TestOpenSandboxThatCannotPauseLeavesItsExpiryAlone(t *testing.T) {
	server := &openSandboxLifecycle{states: []opensandbox.SandboxState{opensandbox.StateRunning}, pauseErr: http.StatusNotImplemented}
	httpServer := httptest.NewServer(server)
	defer httpServer.Close()
	provider := newTestOpenSandboxProvider(t, opensandbox.ConnectionConfig{Domain: httpServer.URL})
	provider.statePoll = time.Millisecond

	if err := provider.Pause(context.Background(), &Session{ID: "osb-1"}, time.Hour); err == nil {
		t.Fatal("a runtime that cannot pause must fail the pause")
	}
	for _, post := range server.posts() {
		if post == "POST /v1/sandboxes/osb-1/renew-expiration" {
			t.Fatal("a sandbox that did not pause was kept past its lease")
		}
	}
}

func TestOpenSandboxResumeWaitsForRunning(t *testing.T) {
	server := &openSandboxLifecycle{states: []opensandbox.SandboxState{
		opensandbox.StatePaused, opensandbox.StatePaused, opensandbox.StatePending, opensandbox.StateRunning,
	}}
	httpServer := httptest.NewServer(server)
	defer httpServer.Close()
	provider := newTestOpenSandboxProvider(t, opensandbox.ConnectionConfig{Domain: httpServer.URL})
	provider.statePoll = time.Millisecond

	if err := provider.Resume(context.Background(), &Session{ID: "osb-1"}, time.Hour); err != nil {
		t.Fatal(err)
	}
	if got := server.posts(); len(got) != 1 || got[0] != "POST /v1/sandboxes/osb-1/resume" {
		t.Fatalf("posts %v", got)
	}
}

func TestOpenSandboxResumeOfARunningSandboxIsANoop(t *testing.T) {
	server := &openSandboxLifecycle{states: []opensandbox.SandboxState{opensandbox.StateRunning}}
	httpServer := httptest.NewServer(server)
	defer httpServer.Close()
	provider := newTestOpenSandboxProvider(t, opensandbox.ConnectionConfig{Domain: httpServer.URL})

	if err := provider.Resume(context.Background(), &Session{ID: "osb-1"}, time.Hour); err != nil {
		t.Fatal(err)
	}
	if got := server.posts(); len(got) != 0 {
		t.Fatalf("posts %v", got)
	}
}

func TestOpenSandboxResumeOfAnEndedSandboxIsMissing(t *testing.T) {
	server := &openSandboxLifecycle{states: []opensandbox.SandboxState{opensandbox.StateTerminated}}
	httpServer := httptest.NewServer(server)
	defer httpServer.Close()
	provider := newTestOpenSandboxProvider(t, opensandbox.ConnectionConfig{Domain: httpServer.URL})

	if err := provider.Resume(context.Background(), &Session{ID: "osb-1"}, time.Hour); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("resume of a terminated sandbox = %v, want ErrSessionNotFound", err)
	}
}

func TestOpenSandboxStateWaitIsBoundedByTheRequestTimeout(t *testing.T) {
	server := &openSandboxLifecycle{states: []opensandbox.SandboxState{opensandbox.StatePaused}}
	httpServer := httptest.NewServer(server)
	defer httpServer.Close()
	provider := newTestOpenSandboxProvider(t, opensandbox.ConnectionConfig{Domain: httpServer.URL, RequestTimeout: 50 * time.Millisecond})
	provider.statePoll = time.Millisecond

	started := time.Now()
	if err := provider.Resume(context.Background(), &Session{ID: "osb-1"}, time.Hour); err == nil {
		t.Fatal("a sandbox that never runs again must fail its resume")
	}
	if time.Since(started) > 5*time.Second {
		t.Fatalf("waited %s", time.Since(started))
	}
}
