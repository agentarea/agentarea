package service

import (
	"strings"
	"testing"
)

func TestToolSourceTakesOnlyAReadOnlyToolWithValidArguments(t *testing.T) {
	tools := []any{
		map[string]any{"name": "get_history", "annotations": map[string]any{"readOnlyHint": true},
			"inputSchema": map[string]any{"required": []any{"chat_id"}, "properties": map[string]any{"chat_id": map[string]any{"type": "string"}}}},
		map[string]any{"name": "send_message", "annotations": map[string]any{"destructiveHint": true}},
		map[string]any{"name": "mark_read"},
	}
	if err := checkToolSource(tools, "get_history", map[string]any{"chat_id": "durov"}); err != nil {
		t.Fatalf("get_history refused: %v", err)
	}
	for name, want := range map[string]string{"send_message": "read-only", "mark_read": "read-only", "nope": "no tool 'nope'"} {
		if err := checkToolSource(tools, name, map[string]any{}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want %q", name, err, want)
		}
	}
	if err := checkToolSource(tools, "get_history", map[string]any{}); err == nil || !strings.Contains(err.Error(), "chat_id") {
		t.Errorf("missing chat_id: err = %v", err)
	}
}

func TestToolSourceTakesOnlyAKnownIDOrder(t *testing.T) {
	for _, ok := range []string{"", "increasing"} {
		if err := checkIDOrder(ok); err != nil {
			t.Errorf("%q refused: %v", ok, err)
		}
	}
	if err := checkIDOrder("random"); err == nil || !strings.Contains(err.Error(), "increasing") {
		t.Errorf("random: err = %v", err)
	}
}
