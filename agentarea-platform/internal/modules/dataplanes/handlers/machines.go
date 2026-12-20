package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	gen "github.com/agentarea/agentarea/agentarea-platform/api/openapi/dataplanes"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/service"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/tunnel"
)

const maxJoinBody = 64 << 10

// Joins a minute from one address and with one token. A fleet that boots at
// once is retried by its machines' restarts.
const (
	joinAddressScope = "dataplane-join-address"
	joinTokenScope   = "dataplane-join-token"
	joinAddressLimit = 30
	joinTokenLimit   = 60
)

// Mount registers the management routes behind workspace, the edge's
// admission into /v1/workspaces/{workspace}.
func Mount(r chi.Router, errs *httpx.Errors, workspace func(http.Handler) http.Handler, s *Server) {
	w := &gen.ServerInterfaceWrapper{
		Handler: gen.NewStrictHandlerWithOptions(s, nil, gen.StrictHTTPServerOptions{
			RequestErrorHandlerFunc: errs.WriteRequest, ResponseErrorHandlerFunc: errs.Write,
		}),
		ErrorHandlerFunc: errs.Write,
	}
	base := r.With(workspace)
	p := httpx.WorkspacePrefix + "/dataplanes"
	base.Get(p, w.ListDataplanesV1DataplanesGet)
	base.Get(p+"/join-tokens", w.ListDataplaneJoinTokensV1DataplanesJoinTokensGet)
	base.Post(p+"/join-tokens", w.CreateDataplaneJoinTokenV1DataplanesJoinTokensPost)
	base.Delete(p+"/join-tokens/{token_id}", w.RevokeDataplaneJoinTokenV1DataplanesJoinTokensTokenIdDelete)
	base.Get(p+"/execution", w.GetDataplaneExecutionV1DataplanesExecutionGet)
	base.Put(p+"/execution", w.PutDataplaneExecutionV1DataplanesExecutionPut)
	base.Get(p+"/registry-credentials", w.ListDataplaneRegistryCredentialsV1DataplanesRegistryCredentialsGet)
	base.Post(p+"/registry-credentials", w.CreateDataplaneRegistryCredentialV1DataplanesRegistryCredentialsPost)
	base.Delete(p+"/registry-credentials/{credential_id}", w.DeleteDataplaneRegistryCredentialV1DataplanesRegistryCredentialsCredentialIdDelete)
	base.Delete(p+"/{dataplane_id}", w.RevokeDataplaneV1DataplanesDataplaneIdDelete)
	base.Put(p+"/{dataplane_id}/labels", w.PutDataplaneLabelsV1DataplanesDataplaneIdLabelsPut)
}

// Machines are the routes a machine calls and the forward between processes.
type Machines struct {
	Svc      *service.Service
	Registry *tunnel.Registry
	Limiter  httpx.RateLimiter
	Log      *slog.Logger
}

// Routes is a mux the machine routes are registered on.
type Routes interface {
	Method(method, path string, h http.Handler)
	// Prefix serves every path under prefix, which ends in a slash.
	Prefix(prefix string, h http.Handler)
}

// Handle registers them on the serve role's or the mcp role's mux. Without a
// tunnel URL the process holds no sockets, so it serves join only.
func (m Machines) Handle(r Routes) {
	r.Method(http.MethodPost, tunnel.JoinPath, http.HandlerFunc(m.join))
	if !m.Registry.Hosts() {
		return
	}
	r.Method(http.MethodGet, tunnel.ConnectPath, http.HandlerFunc(m.connect))
	r.Prefix(tunnel.ForwardPrefix, m.Registry.ForwardHandler())
}

// ChiRoutes registers on a chi router.
type ChiRoutes struct{ R chi.Router }

func (c ChiRoutes) Method(method, path string, h http.Handler) { c.R.Method(method, path, h) }

func (c ChiRoutes) Prefix(prefix string, h http.Handler) { c.R.Handle(prefix+"*", h) }

// MuxRoutes registers on a standard library mux.
type MuxRoutes struct{ M *http.ServeMux }

func (m MuxRoutes) Method(method, path string, h http.Handler) { m.M.Handle(method+" "+path, h) }

func (m MuxRoutes) Prefix(prefix string, h http.Handler) { m.M.Handle(prefix, h) }

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func problem(w http.ResponseWriter, status int, detail string) {
	writeJSON(w, status, map[string]string{"detail": detail})
}

func (m Machines) join(w http.ResponseWriter, r *http.Request) {
	var req domain.JoinRequest
	body, err := io.ReadAll(io.LimitReader(r.Body, maxJoinBody+1))
	if err != nil || len(body) > maxJoinBody || json.Unmarshal(body, &req) != nil {
		problem(w, http.StatusBadRequest, "the join request is not a JSON object of at most 64 KiB")
		return
	}
	if m.throttled(w, r, joinAddressScope, httpx.ClientIdentity(r), joinAddressLimit) ||
		m.throttled(w, r, joinTokenScope, domain.HashSecret(req.Token), joinTokenLimit) {
		return
	}
	joined, err := m.Svc.Join(r.Context(), req)
	var invalid *domain.InvalidError
	switch {
	case err == nil:
		writeJSON(w, http.StatusCreated, joined)
	case service.IsRefused(err):
		problem(w, http.StatusUnauthorized, "join token refused")
	case errors.Is(err, domain.ErrMachineLimit):
		problem(w, http.StatusConflict, err.Error())
	case errors.As(err, &invalid):
		problem(w, http.StatusBadRequest, invalid.Msg)
	default:
		m.Log.ErrorContext(r.Context(), "data plane join failed", "error", err)
		problem(w, http.StatusInternalServerError, "join failed")
	}
}

// throttled answers a join over its limit, or one the limiter cannot count:
// join is rare, so it waits for the limiter rather than going uncounted.
func (m Machines) throttled(w http.ResponseWriter, r *http.Request, scope, identity string, limit int) bool {
	allowed, retryAfter, err := m.Limiter.Take(r.Context(), scope, identity, limit)
	switch {
	case err != nil:
		m.Log.ErrorContext(r.Context(), "could not count a data plane join; refusing it", "scope", scope, "error", err)
		problem(w, http.StatusServiceUnavailable, "join is unavailable; retry shortly")
		return true
	case !allowed:
		m.Log.WarnContext(r.Context(), "data plane join throttled", "scope", scope, "remote_addr", r.RemoteAddr)
		w.Header().Set("Retry-After", strconv.Itoa(max(retryAfter, 1)))
		problem(w, http.StatusTooManyRequests, "too many joins; retry later")
		return true
	}
	return false
}

func (m Machines) connect(w http.ResponseWriter, r *http.Request) {
	key, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		problem(w, http.StatusUnauthorized, "data plane key required")
		return
	}
	d, err := m.Svc.Authenticate(r.Context(), key)
	switch {
	case errors.Is(err, domain.ErrRevoked):
		m.Log.WarnContext(r.Context(), "refused the socket of a revoked data plane", "remote_addr", r.RemoteAddr)
		tunnel.RefuseRevoked(w)
		return
	case service.IsRefused(err):
		m.Log.WarnContext(r.Context(), "refused a data plane socket", "remote_addr", r.RemoteAddr)
		problem(w, http.StatusUnauthorized, "data plane key refused")
		return
	case err != nil:
		m.Log.ErrorContext(r.Context(), "could not authenticate a data plane", "error", err)
		problem(w, http.StatusServiceUnavailable, "data plane authentication failed")
		return
	}
	sock, hello, err := tunnel.Accept(w, r, m.Log)
	if err != nil {
		m.Log.WarnContext(r.Context(), "data plane socket not opened", "dataplane_id", d.ID, "error", err)
		return
	}
	if err := m.Svc.Hello(r.Context(), d, hello); err != nil {
		m.Log.WarnContext(r.Context(), "data plane hello not recorded; dropping its socket", "dataplane_id", d.ID, "error", err)
		_ = sock.Conn.Close()
		return
	}
	sock.MachineID, sock.WorkspaceID = d.ID, d.WorkspaceID
	err = m.Registry.Serve(r.Context(), sock)
	if err != nil && r.Context().Err() == nil {
		m.Log.InfoContext(r.Context(), "data plane socket ended", "dataplane_id", d.ID, "cause", err.Error())
	}
}
