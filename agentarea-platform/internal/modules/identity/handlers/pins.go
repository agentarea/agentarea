package handlers

import (
	"net/http"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/domain"
)

func pinsObject(pins []domain.Pin) wirejson.Object {
	list := make([]any, len(pins))
	for i, p := range pins {
		list[i] = wirejson.Object{{Key: "kind", Value: p.Kind}, {Key: "ref", Value: p.Ref}}
	}
	return wirejson.Object{{Key: "pins", Value: list}}
}

func (s *Server) listPins(w http.ResponseWriter, r *http.Request) error {
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	pins, err := s.svc.Pins(r.Context(), c)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, pinsObject(pins))
}

func (s *Server) setPins(w http.ResponseWriter, r *http.Request) error {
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
			var pin domain.Pin
			for _, f := range []struct {
				key string
				dst *string
			}{{"kind", &pin.Kind}, {"ref", &pin.Ref}} {
				v, has := p.Get(f.key)
				text, isStr := v.(string)
				switch {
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
	saved, err := s.svc.SetPins(r.Context(), c, pins)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, pinsObject(saved))
}
