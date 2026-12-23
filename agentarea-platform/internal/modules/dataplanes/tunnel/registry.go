package tunnel

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/hashicorp/yamux"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/domain"
)

// Leases are the Redis leases dataplane:<id> -> the process holding the
// machine's socket. A lease, not a lock: a newer socket takes it over, and a
// holder that loses it drops its socket.
type Leases interface {
	// Acquire sets the lease to value, whoever held it.
	Acquire(ctx context.Context, id, value string, ttl time.Duration) error
	// Renew extends the lease while it still holds value.
	Renew(ctx context.Context, id, value string, ttl time.Duration) (bool, error)
	// Release removes the lease while it still holds value.
	Release(ctx context.Context, id, value string) error
	Holder(ctx context.Context, id string) (string, bool, error)
	Held(ctx context.Context, ids []string) (map[string]bool, error)
	// Drop removes the lease whoever holds it (a revoked machine).
	Drop(ctx context.Context, id string) error
}

// RegistryConfig wires a Registry.
type RegistryConfig struct {
	Leases Leases
	// Self is this process's internal address other processes forward to.
	Self string
	// Secret authenticates one control-plane process to another.
	Secret string
	// Forward reaches other control-plane processes.
	Forward  http.RoundTripper
	LeaseTTL time.Duration
	// LostGrace is how long a machine whose socket ended may take to come
	// back before it is lost and its workloads are released.
	LostGrace time.Duration
	// Alive runs at every renewal; an error drops the socket (a revoked machine).
	Alive func(ctx context.Context, s Socket) error
	// Connected runs once a socket holds its lease, with a channel closed
	// when this process stops holding it and the transport through it alone;
	// Lost once a socket ends and no process holds the machine.
	Connected func(ctx context.Context, s Socket, done <-chan struct{}, through http.RoundTripper)
	Lost      func(ctx context.Context, machineID string)
	Log       *slog.Logger
}

// Registry is a control-plane process's side of the tunnels: the sockets it
// holds and the way to any machine's host API, here or through the holder.
type Registry struct {
	c        RegistryConfig
	mu       sync.Mutex
	sessions map[string]*session
}

type session struct {
	socket    Socket
	machineID string
	connID    string
	token     string
	mux       *yamux.Session
	transport *http.Transport
}

const minSecret = 32

// NewRegistry checks c.
func NewRegistry(c RegistryConfig) (*Registry, error) {
	switch {
	case c.Leases == nil || c.Forward == nil || c.Log == nil:
		return nil, errors.New("data plane registry needs leases, a forward transport and a logger")
	case len(c.Secret) < minSecret:
		return nil, fmt.Errorf("data plane registry needs an internal secret of at least %d bytes", minSecret)
	case c.LeaseTTL <= 0 || c.LostGrace <= 0:
		return nil, errors.New("data plane lease TTL and lost grace must be positive")
	}
	if c.Self != "" {
		if u, err := url.Parse(c.Self); err != nil || u.Scheme == "" || u.Host == "" {
			return nil, fmt.Errorf("data plane advertise URL %q is not an absolute URL", c.Self)
		}
	}
	return &Registry{c: c, sessions: map[string]*session{}}, nil
}

// Hosts reports whether this process may hold machine sockets.
func (r *Registry) Hosts() bool { return r.c.Self != "" }

// Serve holds an accepted socket until it ends, the lease is lost or ctx
// ends. A newer socket of the same machine replaces this one.
func (r *Registry) Serve(ctx context.Context, s Socket) error {
	if !r.Hosts() {
		_ = s.Conn.Close()
		return errors.New("this process holds no data plane sockets: it has no advertise URL")
	}
	cfg := muxConfig(r.c.Log)
	cfg.AcceptBacklog = 1
	mux, err := yamux.Client(s.Conn, cfg)
	if err != nil {
		_ = s.Conn.Close()
		return fmt.Errorf("open the data plane's streams: %w", err)
	}
	go r.refuseStreams(mux, s.MachineID)
	sess := &session{socket: s, machineID: s.MachineID, connID: uuid.NewString(), token: s.HostToken, mux: mux}
	sess.transport = &http.Transport{
		DialContext:         func(context.Context, string, string) (net.Conn, error) { return mux.Open() },
		MaxIdleConnsPerHost: 64,
		IdleConnTimeout:     90 * time.Second,
	}
	lease := domain.LeaseValue(r.c.Self, sess.connID)
	if err := r.c.Leases.Acquire(ctx, s.MachineID, lease, r.c.LeaseTTL); err != nil {
		_ = mux.Close()
		return fmt.Errorf("take the lease of data plane %s: %w", s.MachineID, err)
	}
	r.mu.Lock()
	previous := r.sessions[s.MachineID]
	r.sessions[s.MachineID] = sess
	r.mu.Unlock()
	if previous != nil {
		previous.close()
	}
	r.c.Log.InfoContext(ctx, "data plane connected", "dataplane_id", s.MachineID, "conn_id", sess.connID)
	if r.c.Connected != nil {
		go r.c.Connected(context.WithoutCancel(ctx), s, mux.CloseChan(), roundTripper(sess.roundTrip))
	}
	err = r.hold(ctx, sess, lease)
	r.end(sess, lease, err)
	return err
}

// refuseStreams ends the socket of a machine that opens a stream: only the
// control plane opens them. It returns when the session closes.
func (r *Registry) refuseStreams(mux *yamux.Session, machineID string) {
	st, err := mux.Accept()
	if err != nil {
		return
	}
	_ = st.Close()
	r.c.Log.Warn("a data plane opened a stream to the control plane; dropping its socket", "dataplane_id", machineID)
	_ = mux.Close()
}

func (r *Registry) hold(ctx context.Context, sess *session, lease string) error {
	t := time.NewTicker(r.c.LeaseTTL / 3)
	defer t.Stop()
	renewed := time.Now()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-sess.mux.CloseChan():
			return nil
		case <-t.C:
		}
		ok, err := r.c.Leases.Renew(ctx, sess.machineID, lease, r.c.LeaseTTL)
		if err != nil {
			// Until the lease would have expired, a failing store is retried.
			if time.Since(renewed) >= r.c.LeaseTTL {
				return fmt.Errorf("renew the lease of data plane %s for its whole life: %w", sess.machineID, err)
			}
			r.c.Log.WarnContext(ctx, "could not renew a data plane lease; retrying", "dataplane_id", sess.machineID, "error", err)
			continue
		}
		renewed = time.Now()
		var alive error
		if r.c.Alive != nil {
			alive = r.c.Alive(ctx, sess.socket)
		}
		if !ok {
			// A lease dropped by a revoke in another process ends the socket
			// as revoked; one a newer socket took over ends it plainly.
			return errors.Join(fmt.Errorf("data plane %s: the lease was taken over or dropped", sess.machineID), alive)
		}
		if errors.Is(alive, domain.ErrKeyRefused) {
			return alive
		}
		if alive != nil {
			r.c.Log.WarnContext(ctx, "could not record that a data plane is alive; keeping its socket", "dataplane_id", sess.machineID, "error", alive)
		}
	}
}

func (r *Registry) end(sess *session, lease string, cause error) {
	revoked := errors.Is(cause, domain.ErrKeyRefused)
	if revoked {
		sess.revoke()
	}
	sess.close()
	r.mu.Lock()
	if r.sessions[sess.machineID] == sess {
		delete(r.sessions, sess.machineID)
	}
	r.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), leaseCallTimeout)
	defer cancel()
	if err := r.c.Leases.Release(ctx, sess.machineID, lease); err != nil {
		r.c.Log.Error("could not release a data plane lease", "dataplane_id", sess.machineID, "error", err)
	}
	r.c.Log.Info("data plane disconnected", "dataplane_id", sess.machineID, "conn_id", sess.connID, "cause", fmt.Sprint(cause))
	if r.c.Lost == nil {
		return
	}
	// A revoked machine is lost at once; any other gets the grace to come back.
	grace := r.c.LostGrace
	if revoked {
		grace = 0
	}
	time.AfterFunc(grace, func() { r.lostUnlessBack(sess.machineID) })
}

// leaseCallTimeout bounds one call to the lease store outside a request.
const leaseCallTimeout = 10 * time.Second

// lostUnlessBack reports a machine lost unless a socket of it is held again,
// here or in another process.
func (r *Registry) lostUnlessBack(id string) {
	ctx, cancel := context.WithTimeout(context.Background(), leaseCallTimeout)
	_, held, err := r.c.Leases.Holder(ctx, id)
	cancel()
	if err != nil {
		r.c.Log.Error("could not read a data plane lease after its socket ended; its workloads stay bound", "dataplane_id", id, "error", err)
		return
	}
	if held {
		r.c.Log.Info("data plane came back within the grace", "dataplane_id", id)
		return
	}
	r.c.Lost(context.Background(), id)
}

func (s *session) revoke() {
	s.socket.revoke()
	s.close()
}

func (s *session) close() {
	_ = s.mux.Close()
	s.transport.CloseIdleConnections()
}

func (s *session) roundTrip(req *http.Request) (*http.Response, error) {
	out := req.Clone(req.Context())
	out.Header.Set("Authorization", "Bearer "+s.token)
	return s.transport.RoundTrip(out)
}

func (r *Registry) local(id string) *session {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.sessions[id]
}

// Connected reports which of ids hold a live socket, in any process.
func (r *Registry) Connected(ctx context.Context, ids []string) (map[string]bool, error) {
	if len(ids) == 0 {
		return map[string]bool{}, nil
	}
	return r.c.Leases.Held(ctx, ids)
}

// Disconnect drops a revoked machine's socket wherever it is held, telling
// the machine it is revoked: the lease goes at once, a holder in another
// process notices at its next renewal.
func (r *Registry) Disconnect(ctx context.Context, id string) error {
	if s := r.local(id); s != nil {
		s.revoke()
	}
	return r.c.Leases.Drop(ctx, id)
}

// Transport routes a request for a machine's internal host through its
// tunnel and every other request to next.
func (r *Registry) Transport(next http.RoundTripper) http.RoundTripper {
	return roundTripper(func(req *http.Request) (*http.Response, error) {
		id, ok := domain.MachineOfHost(req.URL.Host)
		if !ok {
			return next.RoundTrip(req)
		}
		return r.roundTrip(req, id)
	})
}

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func (r *Registry) roundTrip(req *http.Request, id string) (*http.Response, error) {
	if s := r.local(id); s != nil {
		return s.roundTrip(req)
	}
	value, held, err := r.c.Leases.Holder(req.Context(), id)
	if err != nil {
		closeBody(req)
		return nil, fmt.Errorf("read the lease of data plane %s: %w", id, err)
	}
	holder, _, ok := domain.ParseLease(value)
	if !held || !ok || holder == r.c.Self {
		closeBody(req)
		return nil, fmt.Errorf("%w: %s", domain.ErrNotConnected, id)
	}
	base, err := url.Parse(holder)
	if err != nil {
		closeBody(req)
		return nil, fmt.Errorf("data plane %s is held at %q, not a URL: %w", id, holder, err)
	}
	out := req.Clone(req.Context())
	out.URL = base.JoinPath(ForwardPrefix, id, req.URL.EscapedPath())
	if !strings.HasPrefix(out.URL.Path, "/") {
		out.URL.Path = "/" + out.URL.Path
		out.URL.RawPath = ""
	}
	out.URL.RawQuery = req.URL.RawQuery
	out.Host = ""
	out.Header.Set("Authorization", "Bearer "+r.c.Secret)
	resp, err := r.c.Forward.RoundTrip(out)
	// A holder that cannot be dialed crashed with its lease left to expire;
	// the request was never sent, so the caller may go to another machine.
	if op := (*net.OpError)(nil); errors.As(err, &op) && op.Op == "dial" {
		return nil, fmt.Errorf("%w: %s is held at %s, which cannot be reached: %w", domain.ErrNotConnected, id, holder, err)
	}
	return resp, err
}

func closeBody(req *http.Request) {
	if req.Body != nil {
		_ = req.Body.Close()
	}
}

// ForwardHandler serves ForwardPrefix: a request another process sends for a
// machine whose socket this process holds.
func (r *Registry) ForwardHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		presented, _ := strings.CutPrefix(req.Header.Get("Authorization"), "Bearer ")
		if presented == "" || subtle.ConstantTimeCompare([]byte(presented), []byte(r.c.Secret)) != 1 {
			r.c.Log.Warn("refused a forwarded data plane request without the internal secret", "path", req.URL.Path, "remote_addr", req.RemoteAddr)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		rest := strings.TrimPrefix(req.URL.Path, ForwardPrefix)
		id, path, _ := strings.Cut(rest, "/")
		s := r.local(id)
		if s == nil {
			http.Error(w, domain.ErrNotConnected.Error(), http.StatusServiceUnavailable)
			return
		}
		proxy := &httputil.ReverseProxy{
			Transport:     roundTripper(s.roundTrip),
			FlushInterval: -1,
			Rewrite: func(pr *httputil.ProxyRequest) {
				pr.Out.URL = &url.URL{Scheme: "http", Host: domain.InternalHost(id), Path: "/" + path, RawQuery: req.URL.RawQuery}
				pr.Out.Host = ""
			},
			ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
				r.c.Log.Warn("a forwarded data plane request failed", "dataplane_id", id, "error", err)
				http.Error(w, "data plane request failed", http.StatusBadGateway)
			},
		}
		proxy.ServeHTTP(w, req)
	})
}
