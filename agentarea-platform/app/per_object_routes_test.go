package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/serve"
)

// Every entry of the table names a route the serve role mounts: a route that
// was renamed or removed must not leave the table admitting a path that no
// longer checks per object.
func TestPerObjectRoutesAreMounted(t *testing.T) {
	have := mounted(t)
	for _, key := range perObjectRoutes() {
		if !have[key] {
			t.Errorf("per object route %q is not mounted", key)
		}
	}
	// chi reports a pattern without its trailing slash: a mounted route that
	// differs from a tabled one by that slash alone would be taken for it.
	for key := range have {
		if !isPerObjectRoute(key) && (isPerObjectRoute(key+"/") || isPerObjectRoute(strings.TrimSuffix(key, "/"))) {
			t.Errorf("mounted route %q is told from a per object route by its trailing slash alone", key)
		}
	}
}

// routeSpy records the route the edge handed the gate.
type routeSpy struct {
	authn.Gate
	routes []authn.Route
}

func (g *routeSpy) Authenticate(context.Context, *http.Request) (authn.Principal, error) {
	return authn.Principal{UserID: "u"}, nil
}

func (g *routeSpy) Caller(_ context.Context, _ authn.Principal, r authn.Route) (authn.Caller, error) {
	g.routes = append(g.routes, r)
	return authn.Caller{}, nil
}

func TestEdgeMarksOnlyTheTabledRoutesPerObject(t *testing.T) {
	spy := &routeSpy{}
	e := newEdge(spy, authz.Admins{})
	ok := func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }
	h := assemble(t, e.module(), serve.Module{Name: "routes", Mount: func(rt serve.Routes) error {
		w := rt.Mux.Chi().With(e.Workspace)
		w.Get("/v1/workspaces/{workspace}/projects/", ok)
		w.Post("/v1/workspaces/{workspace}/projects/", ok)
		w.Get("/v1/workspaces/{workspace}/projects/{project_id}/files/*", ok)
		w.Get("/v1/workspaces/{workspace}/agents/", ok)
		return nil
	}})
	for _, tc := range []struct {
		method, path string
		want         bool
	}{
		{http.MethodGet, "/v1/workspaces/acme/projects/", true},
		{http.MethodPost, "/v1/workspaces/acme/projects/", false},
		{http.MethodGet, "/v1/workspaces/acme/projects/7d444840-9dc0-11d1-b245-5ffdce74fad2/files/a/b.txt", true},
		{http.MethodGet, "/v1/workspaces/acme/agents/", false},
	} {
		spy.routes = nil
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(tc.method, "http://api.test"+tc.path, nil))
		if len(spy.routes) != 1 || spy.routes[0].PerObject != tc.want || !strings.HasPrefix(spy.routes[0].WorkspaceRef, "acme") {
			t.Errorf("%s %s: routes %+v, want per object %v", tc.method, tc.path, spy.routes, tc.want)
		}
	}
}
