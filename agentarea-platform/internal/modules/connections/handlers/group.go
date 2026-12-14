package handlers

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	gen "github.com/agentarea/agentarea/agentarea-platform/api/openapi/connections"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
)

// group is what each route group's mount reads: the router, the edge, the
// generated wrapper and the workspace-admitted base.
type group struct {
	r       chi.Router
	errs    *httpx.Errors
	e       Edge
	s       *Server
	w       *gen.ServerInterfaceWrapper
	base    chi.Router
	adminOn func(rq request) chi.Router
	// admin refuses a caller who is not the workspace's admin.
	admin func(http.Handler) http.Handler
	ports Ports
}
