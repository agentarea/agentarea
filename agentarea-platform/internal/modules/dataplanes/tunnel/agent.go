package tunnel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/hashicorp/yamux"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/domain"
)

// StateFile holds a joined machine's identity in its state directory.
const StateFile = "dataplane.json"

// State is what a machine keeps on its disk once it joined.
type State struct {
	API         string `json:"api"`
	ID          string `json:"id"`
	WorkspaceID string `json:"workspace_id"`
	Key         string `json:"key"`
}

// EnrolConfig is how a machine joins.
type EnrolConfig struct {
	API       *url.URL
	StateDir  string
	JoinToken string
	Request   domain.JoinRequest
	HTTP      *http.Client
}

// Enrol returns the machine's state: the one on disk, or, on the first start,
// the key the join token is traded for, written there first.
func Enrol(ctx context.Context, c EnrolConfig) (State, error) {
	path := filepath.Join(c.StateDir, StateFile)
	raw, err := os.ReadFile(path)
	switch {
	case err == nil:
		var st State
		if err := json.Unmarshal(raw, &st); err != nil {
			return State{}, fmt.Errorf("data plane state %s: %w", path, err)
		}
		if st.API != c.API.String() {
			return State{}, fmt.Errorf("data plane state %s joined %s, not %s: use another state directory to join another control plane", path, st.API, c.API)
		}
		if st.ID == "" || !domain.IsSecret(st.Key, domain.KeyKind) {
			return State{}, fmt.Errorf("data plane state %s holds no usable key", path)
		}
		return st, nil
	case !errors.Is(err, fs.ErrNotExist):
		return State{}, fmt.Errorf("read data plane state: %w", err)
	}
	if c.JoinToken == "" {
		return State{}, fmt.Errorf("this machine has not joined yet (no %s): give it a join token", path)
	}
	req := c.Request
	req.Token = c.JoinToken
	joined, err := join(ctx, c.HTTP, c.API, req)
	if err != nil {
		return State{}, err
	}
	st := State{API: c.API.String(), ID: joined.ID, WorkspaceID: joined.WorkspaceID, Key: joined.Key}
	if err := writeState(c.StateDir, st); err != nil {
		return State{}, err
	}
	return st, nil
}

func join(ctx context.Context, hc *http.Client, api *url.URL, req domain.JoinRequest) (domain.Joined, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return domain.Joined{}, err
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, api.JoinPath(JoinPath).String(), bytes.NewReader(body))
	if err != nil {
		return domain.Joined{}, err
	}
	r.Header.Set("Content-Type", "application/json")
	resp, err := hc.Do(r)
	if err != nil {
		return domain.Joined{}, fmt.Errorf("join %s: %w", api.Redacted(), err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return domain.Joined{}, fmt.Errorf("join %s refused (%d): %s", api.Redacted(), resp.StatusCode, readError(resp))
	}
	var joined domain.Joined
	if err := json.NewDecoder(resp.Body).Decode(&joined); err != nil {
		return domain.Joined{}, fmt.Errorf("join %s: decode the answer: %w", api.Redacted(), err)
	}
	if joined.ID == "" || joined.Key == "" {
		return domain.Joined{}, fmt.Errorf("join %s: the answer holds no identity", api.Redacted())
	}
	return joined, nil
}

func writeState(dir string, st State) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create data plane state directory: %w", err)
	}
	raw, err := json.Marshal(st)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, StateFile+".*")
	if err != nil {
		return fmt.Errorf("write data plane state: %w", err)
	}
	name := tmp.Name()
	_, werr := tmp.Write(raw)
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr, os.Chmod(name, 0o600)); err != nil {
		_ = os.Remove(name)
		return fmt.Errorf("write data plane state: %w", err)
	}
	if err := os.Rename(name, filepath.Join(dir, StateFile)); err != nil {
		_ = os.Remove(name)
		return fmt.Errorf("write data plane state: %w", err)
	}
	return nil
}

// ConnectConfig is how a machine holds its socket.
type ConnectConfig struct {
	API   *url.URL
	Key   string
	Hello domain.Hello
	// Handler is the host API every stream is served with.
	Handler http.Handler
	// HTTP dials the socket; nil is the default client.
	HTTP *http.Client
	// RetryBase is the first reconnect delay; it doubles to RetryCap.
	RetryBase time.Duration
	RetryCap  time.Duration
	// RefusedRetry is the delay after a refusal that is not a revoke.
	RefusedRetry time.Duration
	Log          *slog.Logger
}

// Connect holds the socket until ctx ends, reconnecting with backoff. Only
// a revoke ends it, with domain.ErrRevoked: a socket closed as revoked, or a
// connect refused as revoked. Any other refusal may be a proxy or a restored
// database; the machine keeps its workloads and knocks again after RefusedRetry.
func Connect(ctx context.Context, c ConnectConfig) error {
	if c.RetryBase <= 0 {
		c.RetryBase = time.Second
	}
	if c.RetryCap <= 0 {
		c.RetryCap = 30 * time.Second
	}
	if c.RefusedRetry <= 0 {
		c.RefusedRetry = 5 * time.Minute
	}
	delay := c.RetryBase
	for {
		began := time.Now()
		err := connectOnce(ctx, c)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, domain.ErrRevoked) {
			return err
		}
		if time.Since(began) > c.RetryCap {
			delay = c.RetryBase
		}
		next := delay
		if errors.Is(err, domain.ErrKeyRefused) {
			next = c.RefusedRetry
			c.Log.Error("the control plane refused this machine's key without revoking it; keeping its workloads", "error", err.Error())
		}
		wait := next/2 + rand.N(next/2+1)
		c.Log.Warn("data plane socket ended; reconnecting", "error", fmt.Sprint(err), "in", wait.String())
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
		delay = min(2*delay, c.RetryCap)
	}
}

func socketURL(api *url.URL) string {
	u := api.JoinPath(ConnectPath)
	switch u.Scheme {
	case "https":
		u.Scheme = "wss"
	case "http":
		u.Scheme = "ws"
	}
	return u.String()
}

func connectOnce(ctx context.Context, c ConnectConfig) error {
	header := http.Header{}
	header.Set("Authorization", "Bearer "+c.Key)
	ws, resp, err := websocket.Dial(ctx, socketURL(c.API), &websocket.DialOptions{HTTPClient: c.HTTP, HTTPHeader: header,
		CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		if resp != nil && (resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden) {
			if refusedAsRevoked(resp.Body) {
				return fmt.Errorf("%w: %s refused the key", domain.ErrRevoked, c.API.Redacted())
			}
			return fmt.Errorf("%w by %s (%d)", domain.ErrKeyRefused, c.API.Redacted(), resp.StatusCode)
		}
		return fmt.Errorf("dial %s: %w", c.API.Redacted(), err)
	}
	hello, err := json.Marshal(c.Hello)
	if err != nil {
		_ = ws.CloseNow()
		return err
	}
	if err := ws.Write(ctx, websocket.MessageText, hello); err != nil {
		_ = ws.CloseNow()
		return fmt.Errorf("send hello: %w", err)
	}
	ws.SetReadLimit(maxFrameBytes)
	conn := &readErr{Conn: websocket.NetConn(ctx, ws, websocket.MessageBinary)}
	mux, err := yamux.Server(conn, muxConfig(c.Log))
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("serve the socket's streams: %w", err)
	}
	c.Log.Info("data plane connected", "api", c.API.Redacted())
	srv := &http.Server{Handler: c.Handler, ReadHeaderTimeout: 30 * time.Second,
		ErrorLog: slog.NewLogLogger(c.Log.Handler(), slog.LevelWarn)}
	stop := context.AfterFunc(ctx, func() { _ = mux.Close() })
	defer stop()
	err = srv.Serve(mux)
	_ = mux.Close()
	if websocket.CloseStatus(conn.err()) == RevokedStatus {
		return fmt.Errorf("%w: %s closed the socket as revoked", domain.ErrRevoked, c.API.Redacted())
	}
	return err
}

// readErr keeps the first error reading the socket: how the control plane
// closed it.
type readErr struct {
	net.Conn
	mu    sync.Mutex
	first error
}

func (c *readErr) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if err != nil {
		c.mu.Lock()
		if c.first == nil {
			c.first = err
		}
		c.mu.Unlock()
	}
	return n, err
}

func (c *readErr) err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.first
}
