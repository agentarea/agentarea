package handlers

import (
	"context"
	"net/http"
	"net/url"
	"slices"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/service"
)

// The /connections routes serve a connection of either kind (ADR-0071): its
// own fields at the top, its kind's in an object named by the kind. Every
// operation on one connection lives under /connections/{id}/...

// itemCommon is whether key is a field every connection has, whatever its kind.
func itemCommon(key string) bool {
	switch key {
	case "id", "name", "description", "auth_config_id", "managed_by", "cost",
		"last_dispatch", "personal", "is_owner", "created_at", "updated_at":
		return true
	}
	return false
}

// itemJSON is one connection: its own fields, its kind, the caller's rights,
// and its kind's fields under "mcp" or "openapi" (the other is null).
func itemJSON(it service.Item) wirejson.Object {
	var full wirejson.Object
	if it.Instance != nil {
		full = instanceJSON(*it.Instance)
	} else {
		full = connectionJSON(*it.API)
	}
	out := wirejson.Object{{Key: "id"}, {Key: "kind", Value: it.Kind}}
	own := wirejson.Object{}
	for _, m := range full {
		switch {
		case m.Key == "id":
			out[0].Value = m.Value
		case itemCommon(m.Key):
			out = append(out, m)
		default:
			own = append(own, m)
		}
	}
	var account any
	if it.Account != "" {
		account = it.Account
	}
	out = append(out,
		wirejson.Member{Key: "account", Value: account},
		wirejson.Member{Key: "can_edit", Value: it.CanEdit},
		wirejson.Member{Key: "can_manage", Value: it.CanManage})
	var mcp, openapi any
	if it.Kind == api.KindMCP {
		mcp = own
	} else {
		openapi = own
	}
	return append(out, wirejson.Member{Key: api.KindMCP, Value: mcp}, wirejson.Member{Key: api.KindOpenAPI, Value: openapi})
}

func mountConnections(g group) {
	svc := g.s.svc
	p := httpx.WorkspacePrefix + "/connections"
	id := []string{"connection_id"}
	route := func(rq request, method, path string, h func(http.ResponseWriter, *http.Request, *service.Service) error) {
		g.base.With(rq.middleware(g.errs)).Method(method, path, g.errs.Handler(func(w http.ResponseWriter, r *http.Request) error {
			return h(w, r, svc)
		}))
	}
	route(request{query: itemsQuery}, http.MethodGet, p+"/", listItems)
	route(request{}, http.MethodPost, p+"/", createItem)
	route(request{pathUUIDs: id}, http.MethodGet, p+"/{connection_id}", getItem)
	route(request{pathUUIDs: id}, http.MethodPatch, p+"/{connection_id}", updateItem)
	route(request{pathUUIDs: id}, http.MethodDelete, p+"/{connection_id}", deleteItem)
}

// itemsQuery is ?kind=mcp|openapi (absent for both) and the page, limit and
// offset, bounded as the API connections list's are.
func itemsQuery(q url.Values, in *input, errs *[]httpx.FieldError) url.Values {
	out := pageQuery(q, in, errs)
	v, ok := last(q, "kind")
	if !ok || v == "" {
		return out
	}
	if v != api.KindMCP && v != api.KindOpenAPI {
		*errs = append(*errs, httpx.ValueError("kind must be 'mcp' or 'openapi'", "query", "kind"))
		return nil
	}
	in.kind = v
	out.Set("kind", v)
	return out
}

func listItems(w http.ResponseWriter, r *http.Request, svc *service.Service) error {
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	in := inputFrom(r.Context())
	items, total, err := svc.Items(r.Context(), c, in.kind, int(in.limit), int(in.offset))
	if err != nil {
		return err
	}
	out := make([]any, 0, len(items))
	for _, it := range items {
		out = append(out, itemJSON(it))
	}
	return response{status: http.StatusOK, body: wirejson.Object{{Key: "items", Value: out}, {Key: "total", Value: total}}}.visit(w)
}

func getItem(w http.ResponseWriter, r *http.Request, svc *service.Service) error {
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	it, err := svc.Item(r.Context(), c, pathID(r, "connection_id"))
	if err != nil {
		return err
	}
	return response{status: http.StatusOK, body: itemJSON(it)}.visit(w)
}

func deleteItem(w http.ResponseWriter, r *http.Request, svc *service.Service) error {
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	if err := svc.DeleteItem(r.Context(), c, pathID(r, "connection_id")); err != nil {
		return err
	}
	return response{status: http.StatusOK, body: wirejson.Object{{Key: "status", Value: "success"}}}.visit(w)
}

// kindBody is the body of a write as its kind's own route reads it: the
// kind's object with the connection's own fields (common) put in. A field
// error inside the kind's object is reported at body.<kind>.<field>.
type kindBody struct {
	kind   string
	merged wirejson.Object
}

// ownField is one of a connection's own fields, whatever its kind: a body
// sets it at its top level, never inside the kind's object.
func ownField(key string) bool {
	switch key {
	case "kind", "name", "description", "cost":
		return true
	}
	return false
}

// kindBodyOf reads a decoded /connections write: kind is the connection's
// (on a create it is the body's "kind"; an update refuses one), common the
// top-level fields every kind has; any other top-level field, the other
// kind's object, or one of the connection's own fields inside the kind's
// object is refused.
func kindBodyOf(v any, kind string, common ...string) (kindBody, error) {
	var fes []httpx.FieldError
	o, ok := model(v, &fes)
	if !ok {
		return kindBody{}, httpx.Validation(fes...)
	}
	if _, has := o.Get("kind"); has && kind != "" {
		fes = append(fes, httpx.ValueError("a connection's kind cannot change", "body", "kind"))
	}
	if kind == "" {
		raw, has := o.Get("kind")
		switch {
		case !has:
			fes = append(fes, httpx.Missing("body", "kind"))
		case raw != api.KindMCP && raw != api.KindOpenAPI:
			fes = append(fes, httpx.ValueError("kind must be 'mcp' or 'openapi'", "body", "kind"))
		default:
			kind, _ = raw.(string)
		}
	}
	merged := wirejson.Object{}
	for _, m := range o {
		switch {
		case m.Key == "kind":
		case m.Key == kind:
			switch inner := m.Value.(type) {
			case wirejson.Object:
				for _, f := range inner {
					if ownField(f.Key) {
						fes = append(fes, httpx.ExtraForbidden("body", kind, f.Key))
						continue
					}
					merged = append(merged, f)
				}
			case nil:
			default:
				fes = append(fes, httpx.ModelAttributesType("body", kind))
			}
		case slices.Contains(common, m.Key):
			merged = append(merged, m)
		case (m.Key == api.KindMCP || m.Key == api.KindOpenAPI) && m.Value == nil:
		default:
			fes = append(fes, httpx.ExtraForbidden("body", m.Key))
		}
	}
	return kindBody{kind: kind, merged: merged}, httpx.Validation(fes...)
}

// located is fes with a field of the kind's object reported inside it.
func (b kindBody) located(fes []httpx.FieldError, common ...string) []httpx.FieldError {
	for i, fe := range fes {
		if len(fe.Loc) < 2 || fe.Loc[0] != "body" {
			continue
		}
		if name, _ := fe.Loc[1].(string); !slices.Contains(common, name) {
			fes[i].Loc = append([]any{"body", b.kind}, fe.Loc[1:]...)
		}
	}
	return fes
}

func createItem(w http.ResponseWriter, r *http.Request, svc *service.Service) error {
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	v, err := readBody(r)
	if err != nil {
		return err
	}
	it, err := createFrom(r.Context(), svc, c, v)
	if err != nil {
		return err
	}
	return response{status: http.StatusCreated, body: itemJSON(it)}.visit(w)
}

// createFrom makes the connection a /connections create body v describes.
func createFrom(ctx context.Context, svc *service.Service, c authn.Caller, v any) (service.Item, error) {
	common := []string{"name", "description"}
	b, err := kindBodyOf(v, "", common...)
	if err != nil {
		return service.Item{}, err
	}
	var fes []httpx.FieldError
	var in input
	var oa service.ConnectionCreate
	if b.kind == api.KindMCP {
		instanceCreateBody(b.merged, &in, &fes)
	} else {
		oa, _ = connectionCreateBody(b.merged, &fes)
	}
	if err := httpx.Validation(b.located(fes, common...)...); err != nil {
		return service.Item{}, err
	}
	return svc.CreateItem(ctx, c, b.kind, in.instance.create, oa)
}

func updateItem(w http.ResponseWriter, r *http.Request, svc *service.Service) error {
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	v, err := readBody(r)
	if err != nil {
		return err
	}
	it, err := updateFrom(r.Context(), svc, c, pathID(r, "connection_id"), v)
	if err != nil {
		return err
	}
	return response{status: http.StatusOK, body: itemJSON(it)}.visit(w)
}

// updateFrom changes the connection id as a /connections patch body v says.
func updateFrom(ctx context.Context, svc *service.Service, c authn.Caller, id uuid.UUID, v any) (service.Item, error) {
	kind, err := svc.ConnectionKind(ctx, c, id)
	if err != nil {
		return service.Item{}, err
	}
	common := []string{"name", "description", "cost"}
	b, err := kindBodyOf(v, kind, common...)
	if err != nil {
		return service.Item{}, err
	}
	if len(b.merged) == 0 {
		return service.Item{}, httpx.BadRequest("No fields to update")
	}
	var fes []httpx.FieldError
	var in input
	var oa service.ConnectionPatch
	if kind == api.KindMCP {
		instanceUpdateBody(b.merged, &in, &fes)
	} else {
		oa, _ = connectionPatchBody(b.merged, &fes)
	}
	if err := httpx.Validation(b.located(fes, common...)...); err != nil {
		return service.Item{}, err
	}
	return svc.UpdateItem(ctx, c, id, in.instance.patch, oa)
}
