package domain

import "testing"

func TestAToolIsForTheModelUnlessItSaysItIsForTheAppOnly(t *testing.T) {
	ui := func(v any) map[string]any {
		return map[string]any{"_meta": map[string]any{"ui": map[string]any{"visibility": v}}}
	}
	for name, c := range map[string]struct {
		tool       map[string]any
		model, app bool
	}{
		"no meta":   {map[string]any{"name": "a"}, true, true},
		"app only":  {ui([]any{"app"}), false, true},
		"both":      {ui([]any{"model", "app"}), true, true},
		"as string": {ui("model"), true, false},
		"empty":     {ui([]any{}), false, false},
	} {
		v := ToolVisibility(c.tool)
		if v["model"] != c.model || v["app"] != c.app || ModelVisible(c.tool) != c.model {
			t.Errorf("%s: %v", name, v)
		}
	}
}

func TestToolSchemaIsTheListedToolsInputSchema(t *testing.T) {
	schema := map[string]any{"type": "object"}
	inst := Instance{Tools: []any{
		map[string]any{"name": "list_issues", "inputSchema": map[string]any{}},
		map[string]any{"name": "list_commits", "inputSchema": schema},
	}}
	if got := inst.ToolSchema("list_commits"); got["type"] != "object" {
		t.Fatalf("schema %v", got)
	}
	if got := inst.ToolSchema("gone"); got != nil {
		t.Fatalf("unknown tool has schema %v", got)
	}
	legacy := Instance{JSONSpec: map[string]any{"available_tools": []any{map[string]any{"name": "a", "inputSchema": schema}}}}
	if legacy.ToolSchema("a") == nil {
		t.Fatal("tools kept in json_spec are not read")
	}
}
