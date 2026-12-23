package api

import (
	"reflect"
	"testing"
)

func TestATaskNarrowsItsConnectionsToTheToolsItLists(t *testing.T) {
	list := func(items ...any) map[string]any { return map[string]any{ParamConnections: items} }
	narrowed := func(id string, tools any) map[string]any { return map[string]any{"id": id, "allowed_tools": tools} }
	for name, c := range map[string]struct {
		params  map[string]any
		want    map[string][]string
		refused bool
	}{
		"none":         {params: map[string]any{}},
		"whole":        {params: list("a", map[string]any{"id": "b"}, narrowed("c", nil))},
		"narrowed":     {params: list("a", narrowed("b", []any{"x", "y"})), want: map[string][]string{"b": {"x", "y"}}},
		"older name":   {params: map[string]any{ParamMCPs: []any{map[string]any{"instance_id": "b", "allowed_tools": []any{"x"}}}}, want: map[string][]string{"b": {"x"}}},
		"to nothing":   {params: list(narrowed("b", []any{})), want: map[string][]string{"b": {}}, refused: true},
		"not a list":   {params: list(narrowed("b", "x")), want: map[string][]string{"b": {}}, refused: true},
		"not names":    {params: list(narrowed("b", []any{"x", 1.0})), want: map[string][]string{"b": {}}, refused: true},
		"listed twice": {params: list(narrowed("b", []any{"x"}), "b"), want: map[string][]string{"b": {"x"}}},
	} {
		if got := ConnectionTools(c.params); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v", name, got)
		}
		if msg := ConnectionToolsProblem(c.params); (msg != "") != c.refused {
			t.Errorf("%s: problem %q", name, msg)
		}
	}
}
