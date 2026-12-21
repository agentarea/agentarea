package harness

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"time"
)

// relayedRequestHeaders are the request headers a streamable-HTTP MCP exchange carries through the relay.
func relayedRequestHeaders() []string {
	return []string{"Content-Type", "Accept", "Mcp-Session-Id", "Mcp-Protocol-Version", "Last-Event-Id"}
}

func relayedResponseHeaders() []string {
	return []string{"Content-Type", "Mcp-Session-Id", "Cache-Control"}
}

func relayPath() *regexp.Regexp { return regexp.MustCompile(`^/([\da-f]+)/tasks/([^/?]+)/mcp/?$`) }

// mcpRelay is the CLI's way to the client's MCP endpoint: a local endpoint per
// task that forwards there with the token of the task's running turn. Between
// turns, or for a task this machine holds no turn of, it refuses. Its address
// carries a random secret; commands the CLI runs in its sandbox cannot reach
// it anyway.
type mcpRelay struct {
	api    *url.URL
	secret string
	turnOf func(taskID string) *turnAssign
	log    *slog.Logger
	client *http.Client
	server *http.Server
	port   int
}

func newRelay(api *url.URL, turnOf func(string) *turnAssign, log *slog.Logger) (*mcpRelay, error) {
	secret := make([]byte, 16)
	if _, err := rand.Read(secret); err != nil {
		return nil, err
	}
	r := &mcpRelay{api: api, secret: hex.EncodeToString(secret), turnOf: turnOf, log: log, client: &http.Client{}}
	r.server = &http.Server{Handler: http.HandlerFunc(r.relay), ReadHeaderTimeout: 10 * time.Second}
	return r, nil
}

func (r *mcpRelay) listen() error {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	addr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		return fmt.Errorf("the relay listens on %s, not TCP", ln.Addr())
	}
	r.port = addr.Port
	go func() {
		if err := r.server.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			r.log.Error("The MCP relay stopped", "error", err.Error())
		}
	}()
	return nil
}

func (r *mcpRelay) close() error { return r.server.Close() }

func (r *mcpRelay) url(taskID string) string {
	return fmt.Sprintf("http://127.0.0.1:%d/%s/tasks/%s/mcp", r.port, r.secret, taskID)
}

func (r *mcpRelay) relay(w http.ResponseWriter, req *http.Request) {
	match := relayPath().FindStringSubmatch(req.URL.EscapedPath())
	if match == nil || subtle.ConstantTimeCompare([]byte(match[1]), []byte(r.secret)) != 1 {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	turn := r.turnOf(match[2])
	if turn == nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		if _, err := io.WriteString(w, `{"jsonrpc":"2.0","id":null,"error":{"code":-32001,"message":"no turn of this task is running"}}`); err != nil {
			r.log.Debug("The MCP relay could not answer", "error", err.Error())
		}
		return
	}
	if err := r.forward(w, req, turn); err != nil {
		r.log.Error("MCP relay", "task_id", turn.TaskID, "error", err.Error())
		if !errors.Is(err, errRelayStream) {
			w.WriteHeader(http.StatusBadGateway)
		}
	}
}

var errRelayStream = errors.New("relaying the answer failed")

func (r *mcpRelay) forward(w http.ResponseWriter, req *http.Request, turn *turnAssign) error {
	in, err := io.ReadAll(req.Body)
	if err != nil {
		return err
	}
	target, err := apiRoute(r.api, turn.MCPPath)
	if err != nil {
		return err
	}
	var payload io.Reader
	switch req.Method {
	case http.MethodGet, http.MethodHead, http.MethodDelete:
	default:
		payload = bytes.NewReader(in)
	}
	up, err := http.NewRequestWithContext(req.Context(), req.Method, target, payload)
	if err != nil {
		return err
	}
	up.Header.Set("Authorization", "Bearer "+turn.Token)
	for _, name := range relayedRequestHeaders() {
		if v := req.Header.Get(name); v != "" {
			up.Header.Set(name, v)
		}
	}
	res, err := r.client.Do(up)
	if err != nil {
		return err
	}
	defer func() {
		if err := res.Body.Close(); err != nil {
			r.log.Debug("Closing the MCP endpoint's answer failed", "error", err.Error())
		}
	}()
	for _, name := range relayedResponseHeaders() {
		if v := res.Header.Get(name); v != "" {
			w.Header().Set(name, v)
		}
	}
	w.WriteHeader(res.StatusCode)
	flusher, _ := w.(http.Flusher)
	buf := make([]byte, 32*1024)
	for {
		n, readErr := res.Body.Read(buf)
		if n > 0 {
			if _, err := w.Write(buf[:n]); err != nil {
				r.log.Debug("The CLI hung up on the MCP relay", "task_id", turn.TaskID, "error", err.Error())
				return nil
			}
			if flusher != nil {
				flusher.Flush()
			}
		}
		if errors.Is(readErr, io.EOF) {
			return nil
		}
		if readErr != nil {
			if errors.Is(readErr, context.Canceled) || req.Context().Err() != nil {
				return nil
			}
			return fmt.Errorf("%w: %w", errRelayStream, readErr)
		}
	}
}
