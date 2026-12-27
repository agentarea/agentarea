package mcpwire

import (
	"encoding/json"
	"math"
	"net/http"
	"strconv"
	"strings"
)

const (
	headerParamPrefix = "Mcp-Param-"
	schemaHeaderKey   = "x-mcp-header"
	maxSafeInteger    = 1<<53 - 1
)

// ParamHeaders mirrors each argument the input schema binds to a header
// (x-mcp-header, at any depth) as Mcp-Param-<name>: a server refuses a request
// that leaves one out. Arguments that are absent, null or not a string, integer
// or boolean send no header, nor does a binding that is not a header name.
func ParamHeaders(schema, args map[string]any) http.Header {
	h := http.Header{}
	collectParamHeaders(h, schema, args)
	return h
}

func collectParamHeaders(h http.Header, schema, args map[string]any) {
	props, _ := schema["properties"].(map[string]any)
	for name, p := range props {
		prop, ok := p.(map[string]any)
		if !ok {
			continue
		}
		arg, present := args[name]
		if header, _ := prop[schemaHeaderKey].(string); validHeaderName(header) && present {
			if v, ok := headerValue(arg); ok {
				h.Set(headerParamPrefix+header, v)
			}
		}
		if nested, ok := arg.(map[string]any); ok {
			collectParamHeaders(h, prop, nested)
		}
	}
}

// validHeaderName is an RFC 9110 token: anything else could not be sent.
func validHeaderName(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		if r > 0x7e || r <= 0x20 || strings.ContainsRune(`"(),/:;<=>?@[\]{}`, r) {
			return false
		}
	}
	return true
}

func headerValue(v any) (string, bool) {
	switch x := v.(type) {
	case string:
		return EncodeHeaderValue(x), true
	case bool:
		return strconv.FormatBool(x), true
	case json.Number:
		n, err := x.Int64()
		if err != nil {
			f, ferr := x.Float64()
			if ferr != nil {
				return "", false
			}
			return integer(f)
		}
		return strconv.FormatInt(n, 10), n >= -maxSafeInteger && n <= maxSafeInteger
	case float64:
		return integer(x)
	case int:
		return strconv.Itoa(x), true
	case int64:
		return strconv.FormatInt(x, 10), true
	}
	return "", false
}

func integer(f float64) (string, bool) {
	if math.IsNaN(f) || math.IsInf(f, 0) || f != math.Trunc(f) || math.Abs(f) > maxSafeInteger {
		return "", false
	}
	return strconv.FormatInt(int64(f), 10), true
}
