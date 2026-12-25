package app

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
)

// isModelsRoute reports whether the request matched a route that calls the
// workspace's models, all a models-only key reaches.
func isModelsRoute(r *http.Request) bool {
	rc := chi.RouteContext(r.Context())
	return rc != nil && strings.HasPrefix(rc.RoutePattern(), httpx.WorkspacePrefix+"/llm/")
}
