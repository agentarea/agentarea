package handlers

import (
	"context"
	"net/http"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/domain"
)

func pinsObject(pins []domain.Pin) wirejson.Object {
	list := make([]any, len(pins))
	for i, p := range pins {
		list[i] = wirejson.Object{{Key: "kind", Value: p.Kind}, {Key: "ref", Value: p.Ref}, {Key: "place", Value: p.Place}}
	}
	return wirejson.Object{{Key: "pins", Value: list}}
}

func (s *Server) listPins(w http.ResponseWriter, r *http.Request) error {
	return getPins(w, r, s.svc.Pins)
}

func (s *Server) listWorkspacePins(w http.ResponseWriter, r *http.Request) error {
	return getPins(w, r, s.svc.WorkspacePins)
}

func (s *Server) setPins(w http.ResponseWriter, r *http.Request) error {
	return putPins(w, r, s.svc.SetPins)
}

func (s *Server) setWorkspacePins(w http.ResponseWriter, r *http.Request) error {
	return putPins(w, r, s.svc.SetWorkspacePins)
}

func getPins(w http.ResponseWriter, r *http.Request, get func(context.Context, authn.Caller) ([]domain.Pin, error)) error {
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	pins, err := get(r.Context(), c)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, pinsObject(pins))
}

func putPins(w http.ResponseWriter, r *http.Request, set func(context.Context, authn.Caller, []domain.Pin) ([]domain.Pin, error)) error {
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	var pins []domain.Pin
	err = body(r, func(o wirejson.Object, errs *[]httpx.FieldError) {
		for _, m := range o {
			if m.Key != "pins" {
				*errs = append(*errs, httpx.ExtraForbidden("body", m.Key))
			}
		}
		raw, ok := o.Get("pins")
		if !ok {
			*errs = append(*errs, httpx.Missing("body", "pins"))
			return
		}
		list, isList := raw.([]any)
		if !isList {
			*errs = append(*errs, httpx.ListType("body", "pins"))
			return
		}
		for i, item := range list {
			p, isObj := item.(wirejson.Object)
			if !isObj {
				*errs = append(*errs, httpx.ModelAttributesType("body", "pins", i))
				continue
			}
			pin := domain.Pin{Place: domain.PlaceSidebar}
			for _, f := range []struct {
				key      string
				dst      *string
				optional bool
			}{{"kind", &pin.Kind, false}, {"ref", &pin.Ref, false}, {"place", &pin.Place, true}} {
				v, has := p.Get(f.key)
				text, isStr := v.(string)
				switch {
				case !has && f.optional:
				case !has:
					*errs = append(*errs, httpx.Missing("body", "pins", i, f.key))
				case !isStr:
					*errs = append(*errs, httpx.StringType("body", "pins", i, f.key))
				default:
					*f.dst = text
				}
			}
			pins = append(pins, pin)
		}
	})
	if err != nil {
		return err
	}
	saved, err := set(r.Context(), c, pins)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, pinsObject(saved))
}
