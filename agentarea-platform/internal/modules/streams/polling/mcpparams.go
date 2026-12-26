package polling

// Mcp-Param headers for MCP Events requests. SEP-3415 has the client mirror
// each argument the event type's inputSchema binds to a header (x-mcp-header,
// at any depth) as Mcp-Param-<name> on events/poll, events/subscribe and
// events/unsubscribe; a server that checks them refuses a request that leaves
// one out. The schema comes from events/list through the gateway, kept per
// instance for eventSchemaTTL.

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	headerParamPrefix = "Mcp-Param-"
	schemaHeaderKey   = "x-mcp-header"
	maxSafeInteger    = 1<<53 - 1
	eventSchemaTTL    = 10 * time.Minute
	maxEventListPages = 20
)

type eventSchemas struct {
	mu    sync.Mutex
	byKey map[string]cachedSchema
}

type cachedSchema struct {
	schema map[string]any
	at     time.Time
}

// paramHeaders is the Mcp-Param headers for an events request with args. A
// failed events/list sends none: the request goes out as it did before.
func (c *MCPClient) paramHeaders(ctx context.Context, instanceID, name string, args map[string]any) http.Header {
	if len(args) == 0 {
		return nil
	}
	schema, err := c.eventSchema(ctx, instanceID, name)
	if err != nil || schema == nil {
		return nil
	}
	h := http.Header{}
	collectParamHeaders(h, schema, args)
	return h
}

func (c *MCPClient) eventSchema(ctx context.Context, instanceID, name string) (map[string]any, error) {
	key := instanceID + "\x00" + name
	c.schemas.mu.Lock()
	cached, ok := c.schemas.byKey[key]
	c.schemas.mu.Unlock()
	if ok && time.Since(cached.at) < eventSchemaTTL {
		return cached.schema, nil
	}
	listed, err := c.listEventSchemas(ctx, instanceID)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	c.schemas.mu.Lock()
	defer c.schemas.mu.Unlock()
	if c.schemas.byKey == nil {
		c.schemas.byKey = map[string]cachedSchema{}
	}
	for event, schema := range listed {
		c.schemas.byKey[instanceID+"\x00"+event] = cachedSchema{schema: schema, at: now}
	}
	if _, found := listed[name]; !found {
		c.schemas.byKey[key] = cachedSchema{at: now}
	}
	return listed[name], nil
}

func (c *MCPClient) listEventSchemas(ctx context.Context, instanceID string) (map[string]map[string]any, error) {
	out := map[string]map[string]any{}
	cursor := ""
	for range maxEventListPages {
		params := map[string]any{}
		if cursor != "" {
			params["cursor"] = cursor
		}
		var page struct {
			Events []struct {
				Name        string         `json:"name"`
				InputSchema map[string]any `json:"inputSchema"`
			} `json:"events"`
			NextCursor string `json:"nextCursor"`
		}
		if err := c.call(ctx, instanceID, "events/list", "", params, nil, &page); err != nil {
			return nil, err
		}
		for _, e := range page.Events {
			out[e.Name] = e.InputSchema
		}
		if page.NextCursor == "" || page.NextCursor == cursor {
			break
		}
		cursor = page.NextCursor
	}
	return out, nil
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
