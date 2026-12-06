package polling

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// MCPToolCall is one tools/call a poller makes as the member who added the source.
type MCPToolCall struct {
	WorkspaceID string
	UserID      string
	InstanceID  string
	Tool        string
	Arguments   map[string]any
}

// MCPToolAnswer is a tool's answer: Failed is the error a failed call reported.
type MCPToolAnswer struct {
	Failed     string
	Structured any
	Text       string
}

// MCPToolCaller runs a tool of a workspace's MCP server (connections' run-time call path).
type MCPToolCaller interface {
	CallTool(ctx context.Context, call MCPToolCall) (MCPToolAnswer, error)
}

// MCPToolTransport calls a read-only tool of an MCP server and treats its answer as a feed: a
// list of items, newest first, each with an id. The cursor is the ids the last answer held, so
// an item not among them is new; the first poll only records them.
type MCPToolTransport struct {
	caller MCPToolCaller
}

// MCPToolConfig is what an mcp_tool source names.
type MCPToolConfig struct {
	Tool      string
	Arguments map[string]any
	// Items is the dotted path of the list in the answer; "" is the answer itself.
	Items string
	// ID is the field of an item that identifies it.
	ID string
}

// ReadMCPToolConfig reads the tool, its arguments (a JSON object), the items path and the id
// field from a source's config.
func ReadMCPToolConfig(config map[string]any) (MCPToolConfig, error) {
	tool, _ := config["tool"].(string)
	if tool == "" {
		return MCPToolConfig{}, errors.New("the source names no tool")
	}
	arguments := map[string]any{}
	if raw, _ := config["arguments"].(string); raw != "" {
		dec := json.NewDecoder(strings.NewReader(raw))
		dec.UseNumber()
		if err := dec.Decode(&arguments); err != nil || arguments == nil {
			return MCPToolConfig{}, errors.New("the source's arguments are not a JSON object")
		}
	}
	items, _ := config["items"].(string)
	id, _ := config["id"].(string)
	if id == "" {
		id = "id"
	}
	return MCPToolConfig{Tool: tool, Arguments: arguments, Items: items, ID: id}, nil
}

// Fetch calls the tool once and returns the items not seen before, oldest first.
func (t *MCPToolTransport) Fetch(ctx context.Context, f Fetch) (Result, error) {
	if f.MCPInstanceID == "" {
		return Result{}, errors.New("the source names no MCP server of its workspace")
	}
	cfg, err := ReadMCPToolConfig(f.Values.Config)
	if err != nil {
		return Result{}, err
	}
	answer, err := t.caller.CallTool(ctx, MCPToolCall{
		WorkspaceID: f.WorkspaceID, UserID: f.CreatedBy, InstanceID: f.MCPInstanceID,
		Tool: cfg.Tool, Arguments: cfg.Arguments,
	})
	if err != nil {
		return Result{}, err
	}
	if answer.Failed != "" {
		return Result{}, fmt.Errorf("tool %s failed: %s", cfg.Tool, answer.Failed)
	}
	items, err := ToolItems(answer, cfg)
	if err != nil {
		return Result{}, err
	}
	return NewFeedItems(items, f.Values.Cursor)
}

// ToolItems reads the answer's items as events: {key, id, item}. The key joins the tool, its
// arguments and the item's id, so sources of one stream that call the tool with other
// arguments (other chats) never share a key.
func ToolItems(answer MCPToolAnswer, cfg MCPToolConfig) ([]map[string]any, error) {
	payload, err := toolPayload(answer)
	if err != nil {
		return nil, fmt.Errorf("tool %s: %w", cfg.Tool, err)
	}
	listed := payload
	if cfg.Items != "" {
		listed = pathValue(payload, cfg.Items)
	}
	list, ok := listed.([]any)
	if !ok {
		where := "the answer"
		if cfg.Items != "" {
			where = "the answer's " + cfg.Items
		}
		return nil, fmt.Errorf("tool %s: %s is not a list", cfg.Tool, where)
	}
	prefix, err := argumentsKey(cfg)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(list))
	for i, el := range list {
		item, ok := el.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("tool %s: item %d is not an object", cfg.Tool, i)
		}
		id, ok := scalarID(item[cfg.ID])
		if !ok {
			return nil, fmt.Errorf("tool %s: item %d has no %s", cfg.Tool, i, cfg.ID)
		}
		out = append(out, map[string]any{"key": prefix + ":" + id, "id": id, "item": item})
	}
	return out, nil
}

// toolPayload is the answer's structured content, else its text read as JSON. A JSON string is
// read again, and {"result": x}, the wrapping an MCP server gives an answer that is not an
// object, is x.
func toolPayload(answer MCPToolAnswer) (any, error) {
	payload := answer.Structured
	if payload == nil {
		if strings.TrimSpace(answer.Text) == "" {
			return nil, errors.New("the answer is empty")
		}
		payload = answer.Text
	}
	if m, ok := payload.(map[string]any); ok && len(m) == 1 {
		if inner, has := m["result"]; has {
			payload = inner
		}
	}
	if s, ok := payload.(string); ok {
		dec := json.NewDecoder(strings.NewReader(s))
		dec.UseNumber()
		var v any
		if err := dec.Decode(&v); err != nil || dec.More() {
			return nil, errors.New("the answer is not JSON")
		}
		payload = v
	}
	return payload, nil
}

func pathValue(data any, path string) any {
	cur := data
	for _, step := range strings.Split(path, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = m[step]
	}
	return cur
}

func scalarID(v any) (string, bool) {
	switch id := v.(type) {
	case string:
		return id, id != ""
	case json.Number:
		return id.String(), true
	case float64:
		return strconv.FormatFloat(id, 'f', -1, 64), true
	case int:
		return strconv.Itoa(id), true
	case int64:
		return strconv.FormatInt(id, 10), true
	}
	return "", false
}

func argumentsKey(cfg MCPToolConfig) (string, error) {
	encoded, err := json.Marshal(cfg.Arguments)
	if err != nil {
		return "", fmt.Errorf("tool %s arguments: %w", cfg.Tool, err)
	}
	sum := sha256.Sum256(encoded)
	return cfg.Tool + ":" + hex.EncodeToString(sum[:])[:16], nil
}
