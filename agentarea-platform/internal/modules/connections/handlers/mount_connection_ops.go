package handlers

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/service"
)

// mountConnectionOps routes what a connection does besides its CRUD, all
// under /connections (ADR-0071):
//
//   - /connections/{id}/<op> for an operation on one connection. One that
//     only its kind has answers 422 for a connection of the other kind.
//   - /connections/<op> for an operation on every connection.
//   - /connections/{kind}/<op> for a collection operation only one kind has:
//     creating from a spec or a catalog item, previews and checks.
//
// Each route asks the graph first, with the permission the per-kind route it
// replaces asked; a route whose port is nil is not mounted.
func mountConnectionOps(g group) {
	svc := g.s.svc
	ports := svc.InstancePorts()
	p := httpx.WorkspacePrefix + "/connections"
	one := p + "/{connection_id}"
	id := []string{"connection_id"}
	route := func(r chi.Router, rq request, method, path string, h func(http.ResponseWriter, *http.Request, *service.Service) error,
		mws ...func(http.Handler) http.Handler) {
		r.With(mws...).With(rq.middleware(g.errs)).Method(method, path, g.errs.Handler(func(w http.ResponseWriter, r *http.Request) error {
			return h(w, r, svc)
		}))
	}
	base, admin := g.base, g.base.With(g.admin)
	view := requires(g.s, g.errs, "view", "connection", "connection_id")
	edit := editsConnection(g.s, g.errs, "connection_id")
	manage := managesFiles(g.s, g.errs, "connection_id")
	sends := sendsCredential(g.s, g.errs, "connection", "connection_id")
	mcp := func(op string) func(http.Handler) http.Handler { return onlyKind(g.s, g.errs, api.KindMCP, op) }

	route(base, request{pathUUIDs: id}, http.MethodPost, one+"/verify", verifyConnection, edit, sends, mcp("verify"))
	route(base, request{pathUUIDs: id}, http.MethodPost, one+"/probe", probeConnection, edit, mcp("probe"))
	route(base, request{pathUUIDs: id}, http.MethodPost, one+"/test-auth", testConnectionAuth, edit, sends, mcp("test-auth"))
	route(base, request{pathUUIDs: id}, http.MethodPost, one+"/discover-tools", discoverTools, edit, sends)
	route(base, request{pathUUIDs: id, body: sharingBody}, http.MethodPut, one+"/sharing", setSharing, view)
	route(base, request{pathUUIDs: id}, http.MethodGet, one+"/people", connectionPeople, view)
	route(base, request{pathUUIDs: id}, http.MethodPut, one+"/people/{user_id}", setPerson(true), view)
	route(base, request{pathUUIDs: id}, http.MethodDelete, one+"/people/{user_id}", setPerson(false), view)
	route(admin, request{pathUUIDs: id}, http.MethodGet, one+"/environment", connectionEnvironment, mcp("environment"))
	route(admin, request{pathUUIDs: id}, http.MethodGet, one+"/oauth-links", connectionOAuthLinks, mcp("oauth-links"))
	if ports.Runtime {
		route(base, request{pathUUIDs: id}, http.MethodPost, one+"/files", addFiles, manage, sends, mcp("files"))
		route(base, request{pathUUIDs: id}, http.MethodPut, one+"/files", pushFiles, manage, sends, mcp("files"))
		route(base, request{pathUUIDs: id}, http.MethodDelete, one+"/files", clearFiles, manage, sends, mcp("files"))
		// Keeping a task's login hands nobody the files, so edit is enough.
		route(base, request{pathUUIDs: append(id, "task_id")}, http.MethodPost, one+"/files/from-task/{task_id}", keepTaskFiles, edit, sends, mcp("files"))
	}
	if ports.Consumers {
		route(base, request{pathUUIDs: id}, http.MethodGet, one+"/consumers", connectionConsumers, view)
	}
	if ports.Policies {
		route(base, request{}, http.MethodGet, p+"/tool-policies", allToolPolicies)
		route(base, request{pathUUIDs: id}, http.MethodGet, one+"/tool-policies", connectionToolPolicies, view)
	}

	route(base, request{body: validateBody}, http.MethodPost, p+"/mcp/validate", validateMCP)
	route(base, request{body: plainDictBody}, http.MethodPost, p+"/mcp/validate-connection", validateMCPConnection)
	if ports.Specs {
		route(base, request{body: withSpecBody}, http.MethodPost, p+"/mcp/with-spec", createWithSpec)
	}
	if ports.Runtime {
		route(base, request{}, http.MethodGet, p+"/mcp/health/containers", containersHealth)
		route(base, request{body: anyDictBody}, http.MethodPost, p+"/mcp/check", checkMCPConfiguration)
	}
	if !svc.OpenAPIWritesReady() {
		return
	}
	route(base, request{body: oaBody(func(v any, errs *[]httpx.FieldError) (struct{}, bool) {
		_, _, ok := previewBody(v, errs)
		return struct{}{}, ok
	})}, http.MethodPost, p+"/openapi/preview-spec", previewSpec)
	if svc.CatalogConnectReady() {
		item := []string{"catalog_item_id"}
		route(base, request{pathUUIDs: item}, http.MethodGet, p+"/openapi/from-catalog/{catalog_item_id}", catalogConnectForm)
		route(base, request{pathUUIDs: item, body: oaBody(catalogConnectBody)}, http.MethodPost,
			p+"/openapi/from-catalog/{catalog_item_id}", connectCatalogAPI)
	}
}

// kindName is a kind as a person knows it.
func kindName(kind string) string {
	if kind == api.KindMCP {
		return "an MCP server"
	}
	return "an API connection"
}

// onlyKind refuses, with 422, an operation only connections of kind have on
// a connection of the other kind: the request is well formed, but names a
// connection it cannot apply to. It runs after the route's graph check.
func onlyKind(s *Server, errs *httpx.Errors, kind, op string) func(http.Handler) http.Handler {
	return checks(errs, "connection_id", func(ctx context.Context, c authn.Caller, id string) error {
		got, err := s.svc.ConnectionKind(ctx, c, uuid.MustParse(id))
		if err != nil {
			return err
		}
		if got != kind {
			return httpx.HTTPError(http.StatusUnprocessableEntity,
				op+" applies to "+kindName(kind)+" only; this connection is "+kindName(got)+" (kind "+got+")")
		}
		return nil
	})
}

func ok(w http.ResponseWriter, body any) error {
	return response{status: http.StatusOK, body: body}.visit(w)
}

func verifyConnection(w http.ResponseWriter, r *http.Request, svc *service.Service) error {
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	id := pathID(r, "connection_id")
	res, err := svc.Verify(r.Context(), c.Workspace, id, true)
	if err != nil {
		return err
	}
	return ok(w, wirejson.Object{{Key: "connection_id", Value: id.String()}, {Key: "verification", Value: res}})
}

func probeConnection(w http.ResponseWriter, r *http.Request, svc *service.Service) error {
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	res, err := svc.Probe(r.Context(), c.Workspace, pathID(r, "connection_id"))
	if err != nil {
		return err
	}
	out := wirejson.Object{{Key: "status", Value: res.Status}, {Key: "methods", Value: res.Methods}}
	if res.HasHints {
		out = append(out, wirejson.Member{Key: "hints", Value: res.Hints})
	}
	return ok(w, out)
}

func testConnectionAuth(w http.ResponseWriter, r *http.Request, svc *service.Service) error {
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	inst, err := svc.GetInstance(r.Context(), c, pathID(r, "connection_id"))
	if err != nil {
		return err
	}
	if inst.AuthConfigID == nil || *inst.AuthConfigID == "" {
		return httpx.HTTPError(http.StatusBadRequest, "No auth config attached to this MCP server")
	}
	return ok(w, wirejson.Object{
		{Key: "status", Value: "pending"},
		{Key: "message", Value: "Auth test queued. Use /connections/mcp/health/containers to verify connectivity once running."},
		{Key: "connection_id", Value: inst.ID},
		{Key: "auth_config_id", Value: *inst.AuthConfigID},
	})
}

// discoverTools reads a connection's tools again: an MCP server is verified
// and its verification returned with them; an API connection's tools come
// from its spec and it has no verification (null).
func discoverTools(w http.ResponseWriter, r *http.Request, svc *service.Service) error {
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	id := pathID(r, "connection_id")
	kind, err := svc.ConnectionKind(r.Context(), c, id)
	if err != nil {
		return err
	}
	if kind == api.KindMCP {
		tools, res, err := svc.DiscoverInstanceTools(r.Context(), c.Workspace, id)
		if err != nil {
			return err
		}
		if tools == nil {
			tools = []any{}
		}
		return ok(w, wirejson.Object{{Key: "connection_id", Value: id.String()}, {Key: "tools", Value: tools}, {Key: "verification", Value: res}})
	}
	d, err := svc.DiscoverTools(r.Context(), c, id)
	if err != nil {
		return discoverError(err)
	}
	return ok(w, wirejson.Object{{Key: "connection_id", Value: d.ConnectionID}, {Key: "tools", Value: oaTools(d.Tools)}, {Key: "verification", Value: nil}})
}

// setSharing shares a connection of either kind with the workspace or makes
// it its owner's again, and answers with the connection.
func setSharing(w http.ResponseWriter, r *http.Request, svc *service.Service) error {
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	id := pathID(r, "connection_id")
	kind, err := svc.ConnectionKind(r.Context(), c, id)
	if err != nil {
		return err
	}
	shared := inputFrom(r.Context()).instance.shared
	if kind == api.KindMCP {
		_, err = svc.SetInstanceSharing(r.Context(), c, id, shared)
	} else {
		_, err = svc.SetConnectionSharing(r.Context(), c, id, shared)
	}
	if err != nil {
		return err
	}
	it, err := svc.Item(r.Context(), c, id)
	if err != nil {
		return err
	}
	return ok(w, itemJSON(it))
}

// connectionPeople answers with the members a personal connection is lent to.
func connectionPeople(w http.ResponseWriter, r *http.Request, svc *service.Service) error {
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	ids, err := svc.People(r.Context(), c, pathID(r, "connection_id").String())
	if err != nil {
		return err
	}
	return ok(w, wirejson.Object{{Key: "user_ids", Value: ids}})
}

// setPerson lends a connection to one member, or takes it back from them.
func setPerson(lent bool) func(http.ResponseWriter, *http.Request, *service.Service) error {
	return func(w http.ResponseWriter, r *http.Request, svc *service.Service) error {
		c, err := caller(r.Context())
		if err != nil {
			return err
		}
		if err := svc.SetPerson(r.Context(), c, pathID(r, "connection_id").String(), chi.URLParam(r, "user_id"), lent); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
}

func connectionEnvironment(w http.ResponseWriter, r *http.Request, svc *service.Service) error {
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	id := pathID(r, "connection_id")
	names, err := svc.InstanceEnvironment(r.Context(), c, id)
	if err != nil {
		return err
	}
	return ok(w, wirejson.Object{
		{Key: "connection_id", Value: id.String()},
		{Key: "env_vars", Value: names},
		{Key: "message", Value: "Connection has " + strconv.Itoa(len(names)) + " environment variables configured"},
	})
}

func connectionOAuthLinks(w http.ResponseWriter, r *http.Request, svc *service.Service) error {
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	rows, err := svc.ListLinks(r.Context(), c, pathID(r, "connection_id"))
	if err != nil {
		return err
	}
	out := make([]any, 0, len(rows))
	for _, l := range rows {
		out = append(out, linkJSON(l))
	}
	return ok(w, out)
}

func connectionConsumers(w http.ResponseWriter, r *http.Request, svc *service.Service) error {
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	rows, err := svc.Consumers(r.Context(), c, pathID(r, "connection_id"))
	if err != nil {
		return err
	}
	out := make([]any, 0, len(rows))
	for _, u := range rows {
		var slug any
		if u.AgentSlug != "" {
			slug = u.AgentSlug
		}
		out = append(out, wirejson.Object{
			{Key: "agent_id", Value: u.AgentID},
			{Key: "agent_name", Value: u.AgentName},
			{Key: "agent_slug", Value: slug},
			{Key: "enabled_tools", Value: stringsOrNil(u.EnabledTools)},
			{Key: "confirm_tools", Value: u.ConfirmTools},
		})
	}
	return ok(w, out)
}

func connectionToolPolicies(w http.ResponseWriter, r *http.Request, svc *service.Service) error {
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	id := pathID(r, "connection_id")
	kind, err := svc.ConnectionKind(r.Context(), c, id)
	if err != nil {
		return err
	}
	var ps []service.ToolPolicy
	if kind == api.KindMCP {
		ps, err = svc.InstanceToolPolicies(r.Context(), c, id)
	} else {
		ps, err = svc.ConnectionToolPolicies(r.Context(), c, id)
	}
	if err != nil {
		return policyRefused(err)
	}
	return ok(w, wirejson.Object{{Key: "tools", Value: toolPoliciesJSON(ps)}})
}

func allToolPolicies(w http.ResponseWriter, r *http.Request, svc *service.Service) error {
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	rows, err := svc.AllToolPolicies(r.Context(), c)
	if err != nil {
		return policyRefused(err)
	}
	out := make([]any, 0, len(rows))
	for _, t := range rows {
		out = append(out, wirejson.Object{{Key: "connection_id", Value: t.ConnectionID}, {Key: "kind", Value: t.Kind},
			{Key: "tools", Value: toolPoliciesJSON(t.Tools)}})
	}
	return ok(w, wirejson.Object{{Key: "connections", Value: out}})
}

// createWithSpec registers an MCP server spec and makes a connection to it in
// one request; a container one answers 202 while it is verified.
func createWithSpec(w http.ResponseWriter, r *http.Request, svc *service.Service) error {
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	in := inputFrom(r.Context()).instance
	if err := withSpecInstanceError(in.create); err != nil {
		return err
	}
	in.create.Name = strings.TrimSpace(in.create.Name)
	v, err := svc.CreateInstanceWithSpec(r.Context(), c, in.server, in.create)
	if err != nil {
		return err
	}
	it, err := svc.Item(r.Context(), c, uuid.MustParse(v.Instance.ID))
	if err != nil {
		return err
	}
	return response{status: created(v), body: itemJSON(it)}.visit(w)
}

func containersHealth(w http.ResponseWriter, r *http.Request, svc *service.Service) error {
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	rows, err := svc.ContainersHealth(r.Context(), c)
	if err != nil {
		return err
	}
	out := make([]any, 0, len(rows))
	healthy := 0
	for _, h := range rows {
		if h.Healthy {
			healthy++
		}
		out = append(out, wirejson.Object{{Key: "connection_id", Value: h.InstanceID}, {Key: "name", Value: h.Name},
			{Key: "healthy", Value: h.Healthy}, {Key: "status", Value: h.Status}})
	}
	return ok(w, wirejson.Object{{Key: "connections", Value: out}, {Key: "total", Value: len(rows)}, {Key: "healthy", Value: healthy}})
}

func checkMCPConfiguration(w http.ResponseWriter, r *http.Request, svc *service.Service) error {
	res, err := svc.CheckConfiguration(r.Context(), inputFrom(r.Context()).instance.check)
	if err != nil {
		return err
	}
	if res.Valid {
		return ok(w, wirejson.Object{{Key: "valid", Value: true}, {Key: "message", Value: res.Message}, {Key: "details", Value: anyOrNil(res.Details)}})
	}
	return ok(w, wirejson.Object{{Key: "valid", Value: false}, {Key: "message", Value: res.Message}, {Key: "status_code", Value: http.StatusBadRequest}})
}
