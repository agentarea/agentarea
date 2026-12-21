// Package tunnel carries the control plane's HTTP calls to a workspace's own
// machine over the one socket the machine dials out (ADR-0075). The machine
// opens no port: it holds a websocket to the control plane, streams are
// multiplexed over it (yamux), the control plane opens one per HTTP request
// and the machine serves each with its host API.
package tunnel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/coder/websocket"
	"github.com/hashicorp/yamux"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/domain"
)

// Paths the machine calls and the one control-plane processes call each other at.
const (
	JoinPath    = "/v1/dataplanes/join"
	ConnectPath = "/v1/dataplanes/connect"
	// ForwardPrefix is where the process holding a machine's socket takes a
	// request for it from another process: ForwardPrefix + <id> + <path>.
	ForwardPrefix = "/internal/dataplanes/"
)

const (
	helloTimeout   = 10 * time.Second
	maxHelloBytes  = 64 << 10
	maxFrameBytes  = 4 << 20
	minHostToken   = 32
	keepAlive      = 15 * time.Second
	streamWriteCap = 30 * time.Second
)

// RevokedStatus closes the socket of a machine the control plane revoked:
// the machine removes its workloads and stops instead of reconnecting.
const (
	RevokedStatus websocket.StatusCode = 4001
	RevokedReason                      = "data plane revoked"
)

// revokedCode marks a refusal of a revoked key, so that a machine tells it
// from a 401 a proxy or a restored database might answer.
const revokedCode = "dataplane_revoked"

// RefuseRevoked answers a connect with a revoked key.
func RefuseRevoked(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	_ = json.NewEncoder(w).Encode(map[string]string{"code": revokedCode, "detail": RevokedReason})
}

// refusedAsRevoked reports whether a refused connect's body is RefuseRevoked's.
func refusedAsRevoked(body io.Reader) bool {
	var answer struct {
		Code string `json:"code"`
	}
	return body != nil && json.NewDecoder(io.LimitReader(body, maxHelloBytes)).Decode(&answer) == nil && answer.Code == revokedCode
}

// Socket is one accepted machine socket.
type Socket struct {
	MachineID   string
	WorkspaceID string
	Conn        net.Conn
	HostToken   string
	ws          *websocket.Conn
}

// revoke tells the machine it is revoked, then drops the socket.
func (s Socket) revoke() {
	if s.ws != nil {
		_ = s.ws.Close(RevokedStatus, RevokedReason)
	}
	_ = s.Conn.Close()
}

// muxConfig is the yamux configuration of both ends.
func muxConfig(log *slog.Logger) *yamux.Config {
	c := yamux.DefaultConfig()
	c.KeepAliveInterval = keepAlive
	c.ConnectionWriteTimeout = streamWriteCap
	c.LogOutput = nil
	c.Logger = slog.NewLogLogger(log.Handler(), slog.LevelWarn)
	return c
}

// Accept upgrades an authenticated connect request and reads the machine's
// hello. The listener's deadlines are cleared: the socket lives for hours.
// The caller names the machine on the Socket it returns.
func Accept(w http.ResponseWriter, r *http.Request, log *slog.Logger) (Socket, domain.Hello, error) {
	rc := http.NewResponseController(w)
	for _, set := range []func(time.Time) error{rc.SetReadDeadline, rc.SetWriteDeadline} {
		if err := set(time.Time{}); err != nil && !errors.Is(err, http.ErrNotSupported) {
			http.Error(w, "the socket cannot be held", http.StatusInternalServerError)
			return Socket{}, domain.Hello{}, fmt.Errorf("clear the listener's deadlines: %w", err)
		}
	}
	// A machine is no browser: it authenticates with its key, never a cookie.
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true, CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		log.Warn("data plane socket upgrade failed", "error", err)
		return Socket{}, domain.Hello{}, err
	}
	c.SetReadLimit(maxHelloBytes)
	hctx, cancel := context.WithTimeout(r.Context(), helloTimeout)
	defer cancel()
	typ, raw, err := c.Read(hctx)
	if err != nil {
		_ = c.Close(websocket.StatusPolicyViolation, "no hello")
		return Socket{}, domain.Hello{}, fmt.Errorf("read the data plane's hello: %w", err)
	}
	var hello domain.Hello
	if typ != websocket.MessageText || json.Unmarshal(raw, &hello) != nil {
		_ = c.Close(websocket.StatusPolicyViolation, "the hello is not JSON")
		return Socket{}, domain.Hello{}, errors.New("the data plane's hello is not JSON")
	}
	if err := validHello(hello); err != nil {
		_ = c.Close(websocket.StatusPolicyViolation, err.Error())
		return Socket{}, domain.Hello{}, err
	}
	c.SetReadLimit(maxFrameBytes)
	return Socket{Conn: websocket.NetConn(context.WithoutCancel(r.Context()), c, websocket.MessageBinary), HostToken: hello.HostToken, ws: c},
		hello, nil
}

func validHello(h domain.Hello) error {
	switch {
	case len(h.HostToken) < minHostToken:
		return fmt.Errorf("the hello's host token must be at least %d characters", minHostToken)
	case h.Name == "" || len(h.Name) > 255:
		return errors.New("the hello must name the machine in at most 255 characters")
	}
	if err := h.ValidateRoles(); err != nil {
		return err
	}
	return domain.ValidateLabels(h.Labels)
}

// readError is a short reading of a refused HTTP answer.
func readError(resp *http.Response) string {
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	return string(b)
}
