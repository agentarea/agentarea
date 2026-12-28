package handlers_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/handlers"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/service"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/store/storetest"
)

// meRouter serves the /v1/me routes to u1, who reads g's workspace; without an edge they have none.
func meRouter(g *streamRig, edge bool) http.Handler {
	svc := service.New(service.Deps{DB: g.db, Graph: g.graph, Agents: storetest.Agents{}, Members: storetest.Members{}, Blocks: storetest.Blocks{}, Archives: storetest.Archives{}})
	p := authn.Principal{UserID: "u1", AccessibleWorkspaces: []string{g.ws.ID()}}
	pass := func(next http.Handler) http.Handler { return next }
	principal := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(authn.WithPrincipal(r.Context(), p)))
		})
	}
	enter := func(_ context.Context, p authn.Principal, _ string) (authn.Caller, error) { return p.Enter(g.ws) }
	if !edge {
		principal = nil
	}
	r := chi.NewRouter()
	handlers.Mount(r, httpx.NewErrors("http://api.test", slog.Default(), handlers.MapError), pass, principal, handlers.New(svc, nil, nil, enter))
	return r
}

func get(h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestMyEventsAndAlertsSayWhatARowNeeds(t *testing.T) {
	g := newStreamRig(t)
	id := g.stream("infra")
	g.event(id, "alert.firing", map[string]any{"body": map[string]any{"commonLabels": map[string]any{"alertname": "DiskFull"},
		"commonAnnotations": map[string]any{"summary": "db-1 is full"}, "token": "BODY-ONLY"}})
	h := meRouter(g, true)
	for path, list := range map[string]string{"/v1/me/events": "events", "/v1/me/alerts": "alerts"} {
		rec := get(h, path)
		m := g.expect(rec, http.StatusOK, "")
		rows := m[list].([]any)
		if len(rows) != 1 || len(m["missing"].([]any)) != 0 {
			t.Fatalf("%s = %s", path, rec.Body)
		}
		row := rows[0].(map[string]any)
		ev := row["event"].(map[string]any)
		if row["workspace_slug"] != g.ws.Slug() || row["stream"].(map[string]any)["name"] != "infra" || ev["title"] != "DiskFull" || ev["text"] != "db-1 is full" {
			t.Errorf("%s row = %v", path, row)
		}
		if strings.Contains(rec.Body.String(), "BODY-ONLY") {
			t.Errorf("%s carries the body", path)
		}
	}
	if m := g.expect(get(h, "/v1/me/alerts"), http.StatusOK, ""); m["alerts"].([]any)[0].(map[string]any)["times"] != 1.0 {
		t.Errorf("alerts = %v", m)
	}
}

func TestMyRoutesValidateTheirQuery(t *testing.T) {
	h := meRouter(newStreamRig(t), true)
	for path, field := range map[string]string{
		"/v1/me/events?limit=201": "limit", "/v1/me/events?before=0": "before", "/v1/me/events?stream_id=x": "stream_id",
		"/v1/me/events?since=yesterday": "since", "/v1/me/events?workspace=" + strings.Repeat("w", 121): "workspace",
		"/v1/me/alerts?limit=0": "limit", "/v1/me/alerts?watched_stream_id=x": "watched_stream_id",
	} {
		rec := get(h, path)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), field) || !json.Valid(rec.Body.Bytes()) {
			t.Errorf("%s = %d %s", path, rec.Code, rec.Body)
		}
	}
}

func TestMyRoutesAreUnmountedWithoutThePrincipalEdge(t *testing.T) {
	h := meRouter(newStreamRig(t), false)
	for _, path := range []string{"/v1/me/events", "/v1/me/alerts"} {
		if rec := get(h, path); rec.Code != http.StatusNotFound {
			t.Errorf("%s = %d", path, rec.Code)
		}
	}
}
