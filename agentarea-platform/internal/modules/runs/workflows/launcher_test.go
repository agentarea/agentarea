package workflows

import (
	"slices"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/store"
)

// A run selects connections of either kind under connections; the MCP-era
// names stay read, so tasks and callers that still send them run as before.
func TestRunSelectsConnectionsAndTheirOlderNames(t *testing.T) {
	for _, tc := range []struct {
		name   string
		params map[string]any
		want   []string
	}{
		{"connections", map[string]any{"connections": []any{"a", map[string]any{"id": "b"}, "a"}}, []string{"a", "b"}},
		{"mcps", map[string]any{"mcps": []any{map[string]any{"instance_id": "a"}}}, []string{"a"}},
		{"mcp", map[string]any{"mcp": []any{"a"}}, []string{"a"}},
		{"mcp_servers", map[string]any{"mcp_servers": []any{"a"}}, []string{"a"}},
		{"connections first", map[string]any{"connections": []any{"a"}, "mcps": []any{"b"}}, []string{"a"}},
		{"none", map[string]any{}, nil},
	} {
		req, err := RunRequestFromTask("ws", store.StoredTask{ID: "t1", Parameters: tc.params})
		if err != nil {
			t.Fatal(err)
		}
		if got := req.Selections.ConnectionIDs; !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}
