package app

import (
	"net/http"
	"slices"

	"github.com/go-chi/chi/v5"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
)

// perObjectRoutes are the workspace routes that check access to each object
// they read, keyed "METHOD /chi/pattern". A person who belongs to a workspace
// without reading its root project reaches only these; every other route, and
// every door that does not enter through the workspace routes, refuses them.
// A route joins the table when it checks per object, not before.
func perObjectRoutes() []string {
	const p = httpx.WorkspacePrefix + "/projects"
	return []string{
		http.MethodGet + " " + p + "/",
		http.MethodGet + " " + p + "/{project_id}",
		http.MethodGet + " " + p + "/{project_id}/files",
		http.MethodGet + " " + p + "/{project_id}/files/*",
		http.MethodGet + " " + p + "/{project_id}/files/download/*",
		http.MethodPost + " " + p + "/{project_id}/files/upload-urls",
		http.MethodDelete + " " + p + "/{project_id}/files/*",
		http.MethodGet + " " + p + "/{project_id}/permissions",
		http.MethodPost + " " + p + "/{project_id}/permissions",
		http.MethodPatch + " " + p + "/{project_id}/permissions/{permission_id}",
		http.MethodDelete + " " + p + "/{project_id}/permissions/{permission_id}",
		http.MethodPut + " " + p + "/{project_id}/shares/mcp-instances/{instance_id}",
		http.MethodDelete + " " + p + "/{project_id}/shares/mcp-instances/{instance_id}",
		http.MethodGet + " " + p + "/{project_id}/apps/{instance_id}",
	}
}

func isPerObjectRoute(key string) bool { return slices.Contains(perObjectRoutes(), key) }

// isPerObject reports whether the request matched a route of the table. It
// runs inside the route's own middleware, after the router settled on a
// pattern. chi reports a pattern without its trailing slash, so the slash
// form is tried too; the table test refuses a mounted route that this makes
// ambiguous.
func isPerObject(r *http.Request) bool {
	rc := chi.RouteContext(r.Context())
	if rc == nil {
		return false
	}
	pattern := r.Method + " " + rc.RoutePattern()
	return isPerObjectRoute(pattern) || isPerObjectRoute(pattern+"/")
}
