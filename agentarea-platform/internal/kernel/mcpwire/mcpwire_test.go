package mcpwire

import (
	"encoding/json"
	"testing"
)

func TestHeaderValuesSurviveTheHeader(t *testing.T) {
	for value, want := range map[string]string{
		"ticket.created":     "ticket.created",
		"":                   "",
		"тикет":              "=?base64?0YLQuNC60LXRgg==?=",
		" padded ":           "=?base64?IHBhZGRlZCA=?=",
		"line1\nline2":       "=?base64?bGluZTEKbGluZTI=?=",
		"=?base64?literal?=": "=?base64?PT9iYXNlNjQ/bGl0ZXJhbD89?=",
		"=?base64?open":      "=?base64?open",
	} {
		got := EncodeHeaderValue(value)
		if got != want {
			t.Errorf("EncodeHeaderValue(%q) = %q, want %q", value, got, want)
		}
		if back, ok := DecodeHeaderValue(got); !ok || back != value {
			t.Errorf("DecodeHeaderValue(%q) = %q, %v, want %q", got, back, ok, value)
		}
	}
	if _, ok := DecodeHeaderValue("=?base64?not base64?="); ok {
		t.Error("a malformed value was decoded")
	}
}

func TestOnlyBoundArgumentsBecomeHeaders(t *testing.T) {
	bound := func(name string) map[string]any { return map[string]any{"x-mcp-header": name} }
	schema := map[string]any{"properties": map[string]any{
		"repo": bound("Repo"), "page": bound("Page"), "big": bound("Big"), "ratio": bound("Ratio"),
		"draft": bound("Draft"), "gone": bound("Gone"), "none": bound("None"), "bad": bound("not a name"),
		"plain": map[string]any{"type": "string"},
		"org":   map[string]any{"properties": map[string]any{"id": bound("Org-Id")}},
	}}
	h := ParamHeaders(schema, map[string]any{
		"repo": "octo/hello", "page": json.Number("2"), "big": float64(1 << 60), "ratio": 0.5, "draft": false,
		"none": nil, "bad": "x", "plain": "x", "org": map[string]any{"id": float64(7)},
	})
	want := map[string]string{"Mcp-Param-Repo": "octo/hello", "Mcp-Param-Page": "2", "Mcp-Param-Draft": "false", "Mcp-Param-Org-Id": "7"}
	for k, v := range want {
		if h.Get(k) != v {
			t.Errorf("%s = %q, want %q", k, h.Get(k), v)
		}
	}
	if len(h) != len(want) {
		t.Errorf("headers = %v, want only %v", h, want)
	}
}
