package docker

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/workload"
	dataplanesapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
)

const pullSecret = "s3cret-token" // pragma: allowlist secret

// engine is a Docker Engine API on a unix socket that answers image pulls.
type engine struct {
	sock   string
	answer func(w http.ResponseWriter)

	mu    sync.Mutex
	pulls []pulled
}

type pulled struct {
	fromImage, tag string
	auth           map[string]string
}

func newEngine(t *testing.T, answer func(w http.ResponseWriter)) *engine {
	t.Helper()
	dir, err := os.MkdirTemp("", "dk")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	e := &engine{sock: filepath.Join(dir, "d.sock"), answer: answer}
	l, err := net.Listen("unix", e.sock)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/images/create" {
			http.Error(w, "unexpected "+r.Method+" "+r.URL.Path, http.StatusNotFound)
			return
		}
		raw, err := base64.URLEncoding.DecodeString(r.Header.Get("X-Registry-Auth"))
		auth := map[string]string{}
		if err == nil {
			_ = json.Unmarshal(raw, &auth)
		}
		e.mu.Lock()
		e.pulls = append(e.pulls, pulled{fromImage: r.URL.Query().Get("fromImage"), tag: r.URL.Query().Get("tag"), auth: auth})
		e.mu.Unlock()
		e.answer(w)
	})}
	go func() { _ = srv.Serve(l) }()
	t.Cleanup(func() { _ = srv.Close() })
	return e
}

func streamed(lines ...string) func(w http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		for _, l := range lines {
			_, _ = w.Write([]byte(l + "\n"))
		}
	}
}

// engineHost is freshHost whose CLI names e as its endpoint.
func engineHost(t *testing.T, e *engine) *fakeRunner {
	return freshHost(t, func(args []string) (reply, bool) {
		if args[0] == "context" {
			return reply{stdout: "unix://" + e.sock + "\n"}, true
		}
		return reply{}, false
	})
}

func authedSpec(image string) workload.Spec {
	s := spec("i-1")
	s.Image = image
	s.PullAuth = &dataplanesapi.RegistryAuth{Registry: dataplanesapi.RegistryHost(image), Username: "bot", Password: pullSecret}
	return s
}

func TestACredentialedPullGoesThroughTheEngineAPIAndNowhereElse(t *testing.T) {
	e := newEngine(t, streamed(`{"status":"Pulling from acme/server"}`, `{"status":"Status: Downloaded newer image"}`))
	r := engineHost(t, e)
	b, logged := newTestBackend(t, testConfig(), r)
	if _, err := b.Create(context.Background(), authedSpec("ghcr.io/acme/server:1")); err != nil {
		t.Fatal(err)
	}
	if len(e.pulls) != 1 {
		t.Fatalf("pulls %+v", e.pulls)
	}
	p := e.pulls[0]
	if p.fromImage != "ghcr.io/acme/server" || p.tag != "1" || p.auth["username"] != "bot" || p.auth["password"] != pullSecret || // pragma: allowlist secret
		p.auth["serveraddress"] != "ghcr.io" {
		t.Fatalf("pulled %+v", p)
	}
	var run []string
	for _, c := range strings.Split(r.joined(), "\n") {
		if strings.HasPrefix(c, "run ") {
			run = strings.Fields(c)
		}
	}
	if !hasFlagPair(run, "--pull", "never") {
		t.Fatalf("the run may pull again, anonymously: %v", run)
	}
	if strings.Contains(r.joined(), pullSecret) || strings.Contains(r.joined(), "login") || strings.Contains(logged.String(), pullSecret) {
		t.Fatalf("the credential reached the CLI or the log:\n%s\n%s", r.joined(), logged.String())
	}
}

func TestAPullOfAnImageNamedByDigestOrNoTagNamesThePlainReference(t *testing.T) {
	digest := "sha256:" + strings.Repeat("ab", 32)
	for image, want := range map[string]pulled{
		"acme/server":                      {fromImage: "acme/server", tag: "latest", auth: map[string]string{"serveraddress": "https://index.docker.io/v1/"}},
		"ghcr.io/acme/server@" + digest:    {fromImage: "ghcr.io/acme/server", tag: digest, auth: map[string]string{"serveraddress": "ghcr.io"}},
		"localhost:5000/acme/server:2.1.0": {fromImage: "localhost:5000/acme/server", tag: "2.1.0", auth: map[string]string{"serveraddress": "localhost:5000"}},
	} {
		e := newEngine(t, streamed(`{"status":"Downloaded"}`))
		b, _ := newTestBackend(t, testConfig(), engineHost(t, e))
		if _, err := b.Create(context.Background(), authedSpec(image)); err != nil {
			t.Fatalf("%s: %v", image, err)
		}
		got := e.pulls[0]
		if got.fromImage != want.fromImage || got.tag != want.tag || got.auth["serveraddress"] != want.auth["serveraddress"] {
			t.Errorf("%s: pulled %+v, want %+v", image, got, want)
		}
	}
}

func TestARefusedCredentialStopsTheWorkloadNamingTheRegistry(t *testing.T) {
	for name, answer := range map[string]func(w http.ResponseWriter){
		"in the stream": streamed(`{"status":"Pulling"}`,
			`{"errorDetail":{"message":"unauthorized: authentication required"},"error":"unauthorized: authentication required"}`),
		"as the status": func(w http.ResponseWriter) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"message":"Head \"https://ghcr.io/v2/acme/server/manifests/1\": denied: denied"}`))
		},
	} {
		e := newEngine(t, answer)
		r := engineHost(t, e)
		b, _ := newTestBackend(t, testConfig(), r)
		_, err := b.Create(context.Background(), authedSpec("ghcr.io/acme/server:1"))
		var refused *workload.PullRefusedError
		if !errors.As(err, &refused) || refused.Registry != "ghcr.io" || !refused.Authenticated {
			t.Fatalf("%s: Create() error = %v", name, err)
		}
		if r.called("run") {
			t.Fatalf("%s: the workload ran after its pull was refused", name)
		}
	}
}

func TestAPullThatFailsForAnotherReasonIsNotCalledARefusal(t *testing.T) {
	e := newEngine(t, streamed(`{"errorDetail":{"message":"manifest unknown"},"error":"manifest unknown"}`))
	b, _ := newTestBackend(t, testConfig(), engineHost(t, e))
	_, err := b.Create(context.Background(), authedSpec("ghcr.io/acme/server:9"))
	var refused *workload.PullRefusedError
	if err == nil || errors.As(err, &refused) || !strings.Contains(err.Error(), "ghcr.io") || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("Create() error = %v", err)
	}
}

func TestACredentialNeedsTheDockerEngine(t *testing.T) {
	cfg := testConfig()
	cfg.Runtime = "podman"
	r := freshHost(t, nil)
	b, _ := newTestBackend(t, cfg, r)
	if _, err := b.Create(context.Background(), authedSpec("ghcr.io/acme/server:1")); err == nil || !strings.Contains(err.Error(), "ghcr.io") {
		t.Fatalf("Create() error = %v", err)
	}
	if r.called("run") {
		t.Fatal("the workload ran without its credential")
	}
}

func TestAnEngineOffTheLocalSocketIsNotSentACredential(t *testing.T) {
	r := freshHost(t, func(args []string) (reply, bool) {
		if args[0] == "context" {
			return reply{stdout: "tcp://10.0.0.5:2375\n"}, true
		}
		return reply{}, false
	})
	b, _ := newTestBackend(t, testConfig(), r)
	if _, err := b.Create(context.Background(), authedSpec("ghcr.io/acme/server:1")); err == nil || !strings.Contains(err.Error(), "tcp://10.0.0.5:2375") {
		t.Fatalf("Create() error = %v", err)
	}
	if r.called("run") {
		t.Fatal("the workload ran without its credential")
	}
}
