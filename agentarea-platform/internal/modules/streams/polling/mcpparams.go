package polling

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/mcpwire"
)

const (
	eventSchemaTTL    = 10 * time.Minute
	maxEventListPages = 20
)

// eventSchemas keeps what events/list answered, per instance, for eventSchemaTTL.
type eventSchemas struct {
	mu         sync.Mutex
	byInstance map[string]listedSchemas
}

type listedSchemas struct {
	byEvent map[string]map[string]any
	at      time.Time
}

func (s *eventSchemas) get(instanceID string) (map[string]map[string]any, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept, ok := s.byInstance[instanceID]
	return kept.byEvent, ok && time.Since(kept.at) < eventSchemaTTL
}

func (s *eventSchemas) put(instanceID string, byEvent map[string]map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.byInstance == nil {
		s.byInstance = map[string]listedSchemas{}
	}
	s.byInstance[instanceID] = listedSchemas{byEvent: byEvent, at: time.Now()}
}

// callEvent is call with the Mcp-Param headers SEP-3415 wants for the arguments
// the event's inputSchema binds to one. A server that refuses the headers of a
// kept schema has changed it since: the schema is listed again and the request
// sent once more.
func (c *MCPClient) callEvent(ctx context.Context, instanceID, method, name string, args map[string]any, params, out any) error {
	if len(args) == 0 {
		return c.call(ctx, instanceID, method, name, params, nil, out)
	}
	schemas, kept := c.schemas.get(instanceID)
	if !kept {
		var err error
		if schemas, err = c.listSchemas(ctx, instanceID); err != nil {
			return fmt.Errorf("%s: %w", method, err)
		}
	}
	err := c.call(ctx, instanceID, method, name, params, mcpwire.ParamHeaders(schemas[name], args), out)
	var rpc *RPCError
	if !kept || !errors.As(err, &rpc) || rpc.Code != mcpwire.CodeHeaderMismatch {
		return err
	}
	schemas, lerr := c.listSchemas(ctx, instanceID)
	if lerr != nil {
		return errors.Join(err, lerr)
	}
	return c.call(ctx, instanceID, method, name, params, mcpwire.ParamHeaders(schemas[name], args), out)
}

// listSchemas is each event's inputSchema as the server lists it now, kept for the next requests.
func (c *MCPClient) listSchemas(ctx context.Context, instanceID string) (map[string]map[string]any, error) {
	byEvent := map[string]map[string]any{}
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
			return nil, fmt.Errorf("list the server's events: %w", err)
		}
		for _, e := range page.Events {
			byEvent[e.Name] = e.InputSchema
		}
		if page.NextCursor == "" || page.NextCursor == cursor {
			break
		}
		cursor = page.NextCursor
	}
	c.schemas.put(instanceID, byEvent)
	return byEvent, nil
}
