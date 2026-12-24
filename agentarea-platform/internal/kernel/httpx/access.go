package httpx

import (
	"bufio"
	"context"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
)

// Log messages alerts are written against: renaming one silences its alert.
const (
	// LogRequest is one served request.
	LogRequest = "http request"
	// LogAudit is one stored audit event, copied where the database's owner cannot change it.
	LogAudit = "audit event"
	// LogDestinationRefused is a request to an address inside a network that somebody chose.
	LogDestinationRefused = "outbound destination refused"
)

// Actor is who a request acts as, as its log line names it.
type Actor struct {
	UserID, WorkspaceID, ClientID string
	// CredentialKind is session, oauth, api_key or turn; KeyID names the key or turn.
	CredentialKind, KeyID string
}

// access is what a request's log line learns while it is served.
type access struct {
	mu      sync.Mutex
	actor   Actor
	refused string
	route   string
	path    string
}

type accessKey struct{}

func noteAccess(ctx context.Context, set func(*access)) {
	if a, ok := ctx.Value(accessKey{}).(*access); ok {
		a.mu.Lock()
		defer a.mu.Unlock()
		set(a)
	}
}

// NoteActor names who ctx's request acts as; an empty field keeps what is known.
func NoteActor(ctx context.Context, by Actor) {
	noteAccess(ctx, func(a *access) {
		for _, f := range [][2]*string{{&a.actor.UserID, &by.UserID}, {&a.actor.WorkspaceID, &by.WorkspaceID}, {&a.actor.ClientID, &by.ClientID},
			{&a.actor.CredentialKind, &by.CredentialKind}, {&a.actor.KeyID, &by.KeyID}} {
			if *f[1] != "" {
				*f[0] = *f[1]
			}
		}
	})
}

// NoteRefused says why ctx's request was not admitted.
func NoteRefused(ctx context.Context, why string) {
	noteAccess(ctx, func(a *access) { a.refused = why })
}

// NoteRoute names the route r matched, once the router has routed it.
func NoteRoute(r *http.Request, pattern string) {
	path := LoggedPath(r)
	noteAccess(r.Context(), func(a *access) { a.route, a.path = pattern, path })
}

// LoggedPath is r's path as a log may hold it, since a path may itself be the
// secret (a webhook's, a folder link's). With a route it is the route's
// pattern, and an admitted caller's names the objects it asked for; without
// one it is the first segment, enough to tell a scan.
func LoggedPath(r *http.Request) string {
	pattern := ""
	rc := chi.RouteContext(r.Context())
	if rc != nil {
		pattern = rc.RoutePattern()
	}
	if pattern == "" {
		first, rest, more := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		if more && rest != "" {
			first += "/..."
		}
		return "/" + clip(first, maxLoggedValue)
	}
	admitted := false
	noteAccess(r.Context(), func(a *access) { admitted = a.actor.UserID != "" })
	if !admitted {
		return pattern
	}
	for i, name := range rc.URLParams.Keys {
		switch {
		case i >= len(rc.URLParams.Values) || !namesObject(name):
		case name == "*":
			if head, ok := strings.CutSuffix(pattern, "*"); ok {
				pattern = head + rc.URLParams.Values[i]
			}
		default:
			pattern = strings.Replace(pattern, "{"+name+"}", rc.URLParams.Values[i], 1)
		}
	}
	return clip(pattern, maxLoggedValue)
}

// namesObject reports a path parameter that says which object was asked for
// and opens nothing by itself. A name not known here stays a placeholder.
func namesObject(param string) bool {
	return param == WorkspaceParam || param == "id" || param == "*" || strings.HasSuffix(param, "_id") && param != "webhook_id"
}

// maxLoggedValue bounds, in bytes, one value a sender chose.
const maxLoggedValue = 300

// LogValue is s as a log line may hold it, when a sender chose how long it is.
func LogValue(s string) string { return clip(s, maxLoggedValue) }

func clip(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	return strings.ToValidUTF8(s[:limit], "") + "..."
}

// WithActor is ctx for work by that outlives or has no request, so what it
// logs still names it.
func WithActor(ctx context.Context, by Actor) context.Context {
	return context.WithValue(ctx, accessKey{}, &access{actor: by})
}

// ActorAttrs are the log attributes naming who ctx acts for and from where.
func ActorAttrs(ctx context.Context) []any {
	var out []any
	add := func(k, v string) {
		if v != "" {
			out = append(out, k, v)
		}
	}
	noteAccess(ctx, func(a *access) {
		add("user_id", a.actor.UserID)
		add("workspace_id", a.actor.WorkspaceID)
		add("client_id", a.actor.ClientID)
		add("credential_kind", a.actor.CredentialKind)
		add("key_id", a.actor.KeyID)
	})
	if from, ok := AuditFrom(ctx); ok {
		add("source_ip", from.SourceIP)
		add("user_agent", from.UserAgent)
		add("request_id", from.RequestID)
	}
	return out
}

// probePaths are asked every few seconds by the cluster itself.
func probePaths() []string { return []string{"/health", "/livez", "/readyz"} }

// AccessLog writes a line per request once it is served, a stream's when it
// ends: who, from where, what and how much. The path is LoggedPath; the query
// is never written, only its parameters' names.
func AccessLog(log *slog.Logger, next http.Handler) http.Handler {
	if log == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a := &access{}
		ctx := context.WithValue(r.Context(), accessKey{}, a)
		cw := &countingWriter{ResponseWriter: w}
		started := time.Now()
		done := false
		defer func() {
			status := cw.status
			switch {
			case !done && status == 0:
				status = http.StatusInternalServerError // a panic Recover answers
			case status == 0:
				status = http.StatusOK
			}
			if slices.Contains(probePaths(), r.URL.Path) && status < http.StatusBadRequest {
				return
			}
			a.mu.Lock()
			route, path, refused := a.route, a.path, a.refused
			a.mu.Unlock()
			if route == "" {
				path = LoggedPath(r)
			}
			attrs := []any{"method", clip(r.Method, 20), "route", route, "path", path, "status", status, "duration_ms", time.Since(started).Milliseconds(),
				"bytes_in", r.ContentLength, "bytes_out", cw.bytes}
			if names := queryNames(r); names != "" {
				attrs = append(attrs, "query_names", names)
			}
			if refused != "" {
				attrs = append(attrs, "refused", refused)
			}
			log.InfoContext(ctx, LogRequest, append(attrs, ActorAttrs(ctx)...)...)
		}()
		next.ServeHTTP(cw, r.WithContext(ctx))
		done = true
	})
}

// maxQueryNames bounds the parameters one line names.
const maxQueryNames = 20

var queryName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.\[\]-]{0,39}$`)

// queryNames passes over what does not look like a parameter's name: a bare
// "?token" is a value.
func queryNames(r *http.Request) string {
	var names []string
	for pair := range strings.SplitSeq(r.URL.RawQuery, "&") {
		name, _, given := strings.Cut(pair, "=")
		if given && queryName.MatchString(name) && !slices.Contains(names, name) {
			names = append(names, name)
		}
		if len(names) == maxQueryNames {
			break
		}
	}
	slices.Sort(names)
	return strings.Join(names, ",")
}

type countingWriter struct {
	http.ResponseWriter
	status int
	bytes  int64
}

func (w *countingWriter) WriteHeader(code int) {
	if w.status == 0 && (code >= 200 || code == http.StatusSwitchingProtocols) {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *countingWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(b)
	w.bytes += int64(n)
	return n, err
}

func (w *countingWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *countingWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if w.status == 0 {
		w.status = http.StatusSwitchingProtocols
	}
	return http.NewResponseController(w.ResponseWriter).Hijack()
}

// ClientIP is the address a request came from. Behind a private or loopback
// peer it is the one that proxy appended last to X-Forwarded-For; the hops
// before it are whatever the sender wrote.
func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if peer := net.ParseIP(host); peer != nil && (peer.IsPrivate() || peer.IsLoopback()) {
		hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
		if last := net.ParseIP(strings.TrimSpace(hops[len(hops)-1])); last != nil {
			return last.String()
		}
	}
	return host
}
