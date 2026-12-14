package handlers

import (
	"io"
	"net/http"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/service"
)

// validateMCP checks an MCP server's settings before a connection is made:
// a URL server is asked for its tools; docker and command ones need nothing.
func validateMCP(w http.ResponseWriter, r *http.Request, svc *service.Service) error {
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	o, err := canonicalBody(r)
	if err != nil {
		return err
	}
	kind, _ := o.Get("type")
	switch kind {
	case "url":
		endpoint, _ := o.Get("endpoint_url")
		u, _ := endpoint.(string)
		if u == "" {
			return ok(w, invalid("endpoint_url is required for type=url"))
		}
		raw, _ := o.Get("headers")
		return ok(w, validationJSON(svc.ValidateConnection(r.Context(), c.Workspace, u, stringMap(raw), "")))
	case "docker", "command":
		return ok(w, wirejson.Object{{Key: "valid", Value: true}, {Key: "errors", Value: []any{}}})
	case "bundle":
		return ok(w, invalid("bundle is not a valid MCP server type"))
	default:
		return ok(w, invalid("Unknown type: "+kind.(string)))
	}
}

// validateMCPConnection lists the tools an MCP server at url serves with the
// headers given, nothing stored.
func validateMCPConnection(w http.ResponseWriter, r *http.Request, svc *service.Service) error {
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	o, err := canonicalBody(r)
	if err != nil {
		return err
	}
	raw, _ := o.Get("url")
	u, _ := raw.(string)
	headers, _ := o.Get("headers")
	serverID := ""
	if sid, ok := o.Get("server_id"); ok {
		if s, ok := sid.(string); ok {
			if parsed, err := uuid.Parse(s); err == nil {
				serverID = parsed.String()
			}
		}
	}
	return ok(w, validationJSON(svc.ValidateConnection(r.Context(), c.Workspace, u, stringMap(headers), serverID)))
}

// canonicalBody is the body the request middleware validated and re-wrote.
func canonicalBody(r *http.Request) (wirejson.Object, error) {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, err
	}
	v, err := wirejson.Unmarshal(raw)
	if err != nil {
		return nil, err
	}
	o, _ := v.(wirejson.Object)
	return o, nil
}

func invalid(msg string) wirejson.Object {
	return wirejson.Object{{Key: "valid", Value: false}, {Key: "errors", Value: []string{msg}}}
}

func validationJSON(res service.Validation) wirejson.Object {
	out := wirejson.Object{{Key: "valid", Value: res.Valid}, {Key: "errors", Value: res.Errors}}
	if res.Valid {
		out = append(out, wirejson.Member{Key: "tool_count", Value: len(res.Tools)}, wirejson.Member{Key: "tools", Value: res.Tools})
	}
	if res.AuthMethods != nil {
		out = append(out, wirejson.Member{Key: "auth_methods", Value: res.AuthMethods})
	}
	return out
}

// stringMap is a headers object's string values.
func stringMap(v any) map[string]string {
	o, ok := v.(wirejson.Object)
	if !ok {
		return nil
	}
	out := map[string]string{}
	for _, m := range o {
		if s, ok := m.Value.(string); ok {
			out[m.Key] = s
		}
	}
	return out
}

// validateBody is ValidateRequest.
func validateBody(v any, _ *input, errs *[]httpx.FieldError) any {
	o, ok := model(v, errs)
	if !ok {
		return nil
	}
	name, _ := optStr(o, "name", errs)
	kind, _ := reqStr(o, "type", errs)
	endpoint, _ := optStr(o, "endpoint_url", errs)
	headers := wirejson.Object{}
	if raw, has := o.Get("headers"); has {
		h, isObj := raw.(wirejson.Object)
		if !isObj {
			*errs = append(*errs, httpx.DictType("body", "headers"))
		}
		for _, m := range h {
			if _, isStr := m.Value.(string); !isStr {
				*errs = append(*errs, httpx.StringType("body", "headers", m.Key))
			}
		}
		if isObj {
			headers = h
		}
	}
	return wirejson.Object{{Key: "name", Value: orNil(name)}, {Key: "type", Value: kind},
		{Key: "endpoint_url", Value: orNil(endpoint)}, {Key: "headers", Value: headers}}
}

// plainDictBody is a `data: dict[str, Any]` body.
func plainDictBody(v any, _ *input, errs *[]httpx.FieldError) any {
	o, ok := v.(wirejson.Object)
	if !ok {
		if _, isAbsent := v.(absent); isAbsent {
			*errs = append(*errs, httpx.Missing("body"))
		} else {
			*errs = append(*errs, httpx.DictType("body"))
		}
		return nil
	}
	return o
}
