package handlers

import (
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/service"
)

// A stored tool without a schema renders the empty object schema the spec
// promises, never null; one with a schema keeps it.
func TestConnectionToolWithoutASchemaTakesNoArguments(t *testing.T) {
	v := service.ConnectionView{Connection: domain.Connection{ID: "c1", Name: "crm", AvailableTools: []domain.Tool{
		{Name: "list_orders", Description: "List"},
		{Name: "get_order", Description: "Get", InputSchema: map[string]any{"type": "object", "required": []any{"id"}}},
	}}}
	raw, err := wirejson.Marshal(connectionJSON(v), wirejson.Compact)
	if err != nil {
		t.Fatal(err)
	}
	got := string(raw)
	for _, want := range []string{
		`{"name":"list_orders","description":"List","inputSchema":{"type":"object","properties":{}}}`,
		`{"name":"get_order","description":"Get","inputSchema":{"required":["id"],"type":"object"}}`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
	if strings.Contains(got, `"inputSchema":null`) {
		t.Errorf("a null schema: %s", got)
	}
}
