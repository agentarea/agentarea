package tunnel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/hashicorp/yamux"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/domain"
)

const (
	machineID = "6f1b0c1e-8a7b-4c55-9d43-2a3c1a0b9e11"
	hostToken = "host-token-0123456789abcdef0123456789abcdef" // pragma: allowlist secret
	secret    = "internal-secret-0123456789abcdef0123456789"  // pragma: allowlist secret
)

// memLeases is the Redis lease store in memory.
type memLeases struct {
	mu sync.Mutex
	v  map[string]string
	// failRenew fails that many renewals as an unreachable Redis would.
	failRenew int
}

func newMemLeases() *memLeases { return &memLeases{v: map[string]string{}} }

func (m *memLeases) Acquire(_ context.Context, id, value string, _ time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.v[id] = value
	return nil
}

func (m *memLeases) Renew(_ context.Context, id, value string, _ time.Duration) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failRenew > 0 {
		m.failRenew--
		return false, errors.New("redis unreachable")
	}
	return m.v[id] == value, nil
}

func (m *memLeases) Release(_ context.Context, id, value string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.v[id] == value {
		delete(m.v, id)
	}
	return nil
}

func (m *memLeases) Holder(_ context.Context, id string) (string, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.v[id]
	return v, ok, nil
}

func (m *memLeases) Held(_ context.Context, ids []string) (map[string]bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]bool{}
	for _, id := range ids {
		if _, ok := m.v[id]; ok {
			out[id] = true
		}
	}
	return out, nil
}

func (m *memLeases) Drop(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.v, id)
	return nil
}

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// controlPlane is one control-plane process: a registry and the listener
// that accepts machine sockets and forwarded requests.
type controlPlane struct {
	reg      *Registry
	srv      *httptest.Server
	lost     chan string
	accepted chan string
	revoked  atomic.Bool
	// aliveFails fails that many alive checks as an unreachable database would.
	aliveFails atomic.Int32
}

const testGrace = 600 * time.Millisecond

func newControlPlane(t *testing.T, leases Leases, keyOK func(string) bool) *controlPlane {
	t.Helper()
	cp := &controlPlane{lost: make(chan string, 8), accepted: make(chan string, 8)}
	mux := http.NewServeMux()
	cp.srv = httptest.NewServer(mux)
	t.Cleanup(cp.srv.Close)
	reg, err := NewRegistry(RegistryConfig{
		Leases: leases, Self: cp.srv.URL, Secret: secret, Forward: http.DefaultTransport,
		LeaseTTL: 300 * time.Millisecond, Log: quiet(),
		Lost:      func(_ context.Context, id string) { cp.lost <- id },
		LostGrace: testGrace,
		Alive: func(context.Context, Socket) error {
			if cp.revoked.Load() {
				return fmt.Errorf("%w: revoked", domain.ErrKeyRefused)
			}
			if cp.aliveFails.Add(-1) >= 0 {
				return errors.New("database unreachable")
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	cp.reg = reg
	mux.Handle(ForwardPrefix, reg.ForwardHandler())
	mux.HandleFunc("GET "+ConnectPath, func(w http.ResponseWriter, r *http.Request) {
		key, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if key == revokedKey {
			RefuseRevoked(w)
			return
		}
		if !keyOK(key) {
			http.Error(w, "refused", http.StatusUnauthorized)
			return
		}
		sock, hello, err := Accept(w, r, quiet())
		if err != nil {
			return
		}
		if hello.HostToken != hostToken || hello.Name != "box-1" {
			t.Errorf("hello %+v", hello)
		}
		cp.accepted <- machineID
		sock.MachineID = machineID
		_ = reg.Serve(r.Context(), sock)
	})
	return cp
}

// host is the machine's host API as the tests see it: it echoes what it got.
func host() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+hostToken {
			http.Error(w, "no host token", http.StatusUnauthorized)
			return
		}
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("X-Path", r.URL.Path)
		_, _ = io.WriteString(w, r.Method+" "+r.URL.RequestURI()+" "+string(body))
	})
}

func runAgent(t *testing.T, ctx context.Context, api string, key string) chan error {
	t.Helper()
	u, err := url.Parse(api)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		done <- Connect(ctx, ConnectConfig{API: u, Key: key, Handler: host(), Log: quiet(), RetryBase: 20 * time.Millisecond,
			Hello: domain.Hello{Name: "box-1", Labels: map[string]string{"region": "eu"}, HostToken: hostToken, Backend: "docker"}})
	}()
	return done
}

func waitAccepted(t *testing.T, cp *controlPlane) {
	t.Helper()
	select {
	case <-cp.accepted:
	case <-time.After(5 * time.Second):
		t.Fatal("the machine's socket was not accepted")
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		held, _ := cp.reg.Connected(context.Background(), []string{machineID})
		if held[machineID] {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the lease was not taken")
}

func call(t *testing.T, rt http.RoundTripper, method, path, body string) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequest(method, "http://"+domain.InternalHost(machineID)+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := (&http.Client{Transport: rt, Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	return resp, string(b)
}

func TestARequestReachesTheMachineThroughItsSocketWithTheHostToken(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cp := newControlPlane(t, newMemLeases(), func(k string) bool { return k == "key-1" })
	done := runAgent(t, ctx, cp.srv.URL, "key-1")
	waitAccepted(t, cp)
	resp, body := call(t, cp.reg.Transport(http.DefaultTransport), http.MethodPost, "/dataplane/v1/instances?x=1", "spec")
	if resp.StatusCode != http.StatusOK || body != "POST /dataplane/v1/instances?x=1 spec" {
		t.Fatalf("%d %q", resp.StatusCode, body)
	}
	cancel()
	if err := <-done; err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("agent: %v", err)
	}
}

func TestAProcessWithoutTheSocketForwardsToTheHolder(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	leases := newMemLeases()
	holder := newControlPlane(t, leases, func(k string) bool { return k == "key-1" })
	other := newControlPlane(t, leases, func(string) bool { return false })
	runAgent(t, ctx, holder.srv.URL, "key-1")
	waitAccepted(t, holder)
	resp, body := call(t, other.reg.Transport(http.DefaultTransport), http.MethodGet, "/dataplane/v1/instances/abc", "")
	if resp.StatusCode != http.StatusOK || body != "GET /dataplane/v1/instances/abc " {
		t.Fatalf("%d %q", resp.StatusCode, body)
	}
}

func TestTheForwardEndpointRefusesAnyoneWithoutTheInternalSecret(t *testing.T) {
	cp := newControlPlane(t, newMemLeases(), func(string) bool { return false })
	resp, err := http.Get(cp.srv.URL + ForwardPrefix + machineID + "/dataplane/v1/reservation")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("%d", resp.StatusCode)
	}
}

func TestAMachineWithNoLeaseIsNotConnected(t *testing.T) {
	cp := newControlPlane(t, newMemLeases(), func(string) bool { return false })
	req, _ := http.NewRequest(http.MethodGet, "http://"+domain.InternalHost(machineID)+"/x", nil)
	_, err := cp.reg.Transport(http.DefaultTransport).RoundTrip(req)
	if !errors.Is(err, domain.ErrNotConnected) {
		t.Fatalf("err %v", err)
	}
}

func TestOtherHostsGoToTheNextTransport(t *testing.T) {
	cp := newControlPlane(t, newMemLeases(), func(string) bool { return false })
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "plain") }))
	defer plain.Close()
	resp, err := (&http.Client{Transport: cp.reg.Transport(http.DefaultTransport)}).Get(plain.URL)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if string(b) != "plain" {
		t.Fatalf("%q", b)
	}
}

// A socket that drops and comes back within the grace keeps the machine's
// workloads: it is never reported lost.
func TestAMachineThatReconnectsWithinTheGraceIsNotLost(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	leases := newMemLeases()
	cp := newControlPlane(t, leases, func(k string) bool { return k == "key-1" })
	runAgent(t, ctx, cp.srv.URL, "key-1")
	waitAccepted(t, cp)
	if err := leases.Drop(ctx, machineID); err != nil {
		t.Fatal(err)
	}
	waitAccepted(t, cp)
	select {
	case id := <-cp.lost:
		t.Fatalf("%s reported lost though it reconnected within the grace", id)
	case <-time.After(2 * testGrace):
	}
	resp, _ := call(t, cp.reg.Transport(http.DefaultTransport), http.MethodGet, "/dataplane/v1/reservation", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("after reconnect %d", resp.StatusCode)
	}
}

func TestAMachineGoneForTheGraceIsLost(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cp := newControlPlane(t, newMemLeases(), func(string) bool { return true })
	runAgent(t, ctx, cp.srv.URL, "key-1")
	waitAccepted(t, cp)
	gone := time.Now()
	cancel()
	select {
	case <-cp.lost:
		if waited := time.Since(gone); waited < testGrace/2 {
			t.Fatalf("lost after %s, before the grace", waited)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a machine gone past the grace was never lost")
	}
}

// Redis or the database failing for less than the lease's life is no reason
// to drop a machine's socket.
func TestATransientFailureKeepsTheSocket(t *testing.T) {
	leases := newMemLeases()
	cp := newControlPlane(t, leases, func(string) bool { return true })
	runAgent(t, t.Context(), cp.srv.URL, "key-1")
	waitAccepted(t, cp)
	leases.mu.Lock()
	leases.failRenew = 1
	leases.mu.Unlock()
	cp.aliveFails.Store(2)
	select {
	case <-cp.accepted:
		t.Fatal("the socket was dropped and reopened over a transient failure")
	case <-time.After(1500 * time.Millisecond):
	}
}

func TestRenewalsFailingForTheLeasesLifeEndTheSocket(t *testing.T) {
	leases := newMemLeases()
	cp := newControlPlane(t, leases, func(string) bool { return true })
	runAgent(t, t.Context(), cp.srv.URL, "key-1")
	waitAccepted(t, cp)
	leases.mu.Lock()
	leases.failRenew = 1 << 20
	leases.mu.Unlock()
	select {
	case <-cp.accepted:
	case <-time.After(5 * time.Second):
		t.Fatal("a socket whose lease could not be renewed for its whole life was kept")
	}
	leases.mu.Lock()
	leases.failRenew = 0
	leases.mu.Unlock()
}

const revokedKey = "revoked-key"

func TestAKeyRefusedAsRevokedStopsTheMachine(t *testing.T) {
	cp := newControlPlane(t, newMemLeases(), func(string) bool { return false })
	done := runAgent(t, context.Background(), cp.srv.URL, revokedKey)
	select {
	case err := <-done:
		if !errors.Is(err, domain.ErrRevoked) {
			t.Fatalf("err %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a revoked key kept retrying")
	}
}

// A bare 401 may be a proxy, a WAF or a restored database: the machine keeps
// its workloads and keeps knocking, slowly.
func TestABareRefusalKeepsTheMachineRetrying(t *testing.T) {
	var knocks atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		knocks.Add(1)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- Connect(ctx, ConnectConfig{API: u, Key: "key-1", Handler: host(), Log: quiet(), RetryBase: 10 * time.Millisecond,
			RefusedRetry: 200 * time.Millisecond, Hello: domain.Hello{Name: "box-1", HostToken: hostToken}})
	}()
	time.Sleep(700 * time.Millisecond)
	select {
	case err := <-done:
		t.Fatalf("a bare refusal stopped the machine: %v", err)
	default:
	}
	if n := knocks.Load(); n < 2 || n > 8 {
		t.Fatalf("knocked %d times in 700ms: not the refused backoff", n)
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v", err)
	}
}

func revokedStop(t *testing.T, done chan error) {
	t.Helper()
	select {
	case err := <-done:
		if !errors.Is(err, domain.ErrRevoked) || !strings.Contains(err.Error(), RevokedReason) {
			t.Fatalf("err %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("a revoked machine kept its socket or reconnected")
	}
}

// The key still opens a socket here: only the close status stops the machine.
func TestARevokedMachineIsToldSoAndStops(t *testing.T) {
	cp := newControlPlane(t, newMemLeases(), func(string) bool { return true })
	done := runAgent(t, context.Background(), cp.srv.URL, "key-1")
	waitAccepted(t, cp)
	if err := cp.reg.Disconnect(context.Background(), machineID); err != nil {
		t.Fatal(err)
	}
	revokedStop(t, done)
}

func TestARevokeInAnotherProcessReachesTheMachine(t *testing.T) {
	leases := newMemLeases()
	holder := newControlPlane(t, leases, func(string) bool { return true })
	other := newControlPlane(t, leases, func(string) bool { return true })
	done := runAgent(t, context.Background(), holder.srv.URL, "key-1")
	waitAccepted(t, holder)
	holder.revoked.Store(true)
	if err := other.reg.Disconnect(context.Background(), machineID); err != nil {
		t.Fatal(err)
	}
	revokedStop(t, done)
}

func TestStateIsJoinedOnceThenReused(t *testing.T) {
	dir := t.TempDir()
	joins := 0
	key, _, _, err := domain.NewSecret(domain.KeyKind)
	if err != nil {
		t.Fatal(err)
	}
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != JoinPath || r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		joins++
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"`+machineID+`","workspace_id":"ws1","key":"`+key+`"}`)
	}))
	defer api.Close()
	u, _ := url.Parse(api.URL)
	for range 2 {
		st, err := Enrol(context.Background(), EnrolConfig{API: u, StateDir: dir, JoinToken: "aadpj_t", HTTP: api.Client(),
			Request: domain.JoinRequest{Name: "box-1"}})
		if err != nil {
			t.Fatal(err)
		}
		if st.ID != machineID || st.Key != key {
			t.Fatalf("state %+v", st)
		}
	}
	if joins != 1 {
		t.Fatalf("joined %d times", joins)
	}
	info, err := os.Stat(filepath.Join(dir, StateFile))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("state file mode %v", info.Mode().Perm())
	}
	other, _ := url.Parse("https://elsewhere.example")
	if _, err := Enrol(context.Background(), EnrolConfig{API: other, StateDir: dir, JoinToken: "aadpj_t", HTTP: api.Client()}); err == nil {
		t.Fatal("a state joined to one API was used against another")
	}
}

// The control plane opens every stream; one a machine opens ends its socket
// instead of queueing in a backlog nobody reads.
func TestAStreamTheMachineOpensEndsItsSocket(t *testing.T) {
	cp := newControlPlane(t, newMemLeases(), func(string) bool { return true })
	ctx := t.Context()
	header := http.Header{"Authorization": {"Bearer key-1"}}
	ws, _, err := websocket.Dial(ctx, strings.Replace(cp.srv.URL, "http", "ws", 1)+ConnectPath, &websocket.DialOptions{HTTPHeader: header})
	if err != nil {
		t.Fatal(err)
	}
	hello, _ := json.Marshal(domain.Hello{Name: "box-1", HostToken: hostToken})
	if err := ws.Write(ctx, websocket.MessageText, hello); err != nil {
		t.Fatal(err)
	}
	mux, err := yamux.Server(websocket.NetConn(ctx, ws, websocket.MessageBinary), nil)
	if err != nil {
		t.Fatal(err)
	}
	waitAccepted(t, cp)
	if _, err := mux.Open(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-mux.CloseChan():
	case <-time.After(5 * time.Second):
		t.Fatal("a stream the machine opened left its socket open")
	}
}

// A process that held a machine's socket and crashed leaves its lease for up
// to a TTL: the machine is not connected, so its caller may place elsewhere.
func TestAMachineHeldByADeadProcessIsNotConnected(t *testing.T) {
	leases := newMemLeases()
	cp := newControlPlane(t, leases, func(string) bool { return true })
	dead := httptest.NewServer(http.NotFoundHandler())
	deadURL := dead.URL
	dead.Close()
	machine := "5b0f3a52-8b8a-4b0e-9a65-0e7f1f0c2a11"
	leases.v[machine] = domain.LeaseValue(deadURL, "conn-1")
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, api.BaseURL(machine)+"/dataplane/v1/instances", nil)
	_, err := cp.reg.Transport(http.DefaultTransport).RoundTrip(req)
	if !errors.Is(err, api.ErrUnavailable) {
		t.Fatalf("a dead holder was not an unavailable machine: %v", err)
	}
}
