package api

import "testing"

func TestTaskAsk(t *testing.T) {
	for _, tc := range []struct {
		name   string
		params map[string]any
		want   string
	}{
		{"none", nil, "Plan the episodes."},
		{"only platform keys", map[string]any{"session": map[string]any{"continue": true}, "files": []any{"a"}, "model_override": "m"}, "Plan the episodes."},
		{"values in name order", map[string]any{"count": "1", "tags": []any{"a", "b"}, "draft": true, "delivery_address": "x"},
			"Plan the episodes.\n\nParameters:\n- count: 1\n- draft: true\n- tags: [\"a\",\"b\"]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := TaskAsk("Plan the episodes.", tc.params)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}
}

func TestTaskAskLeavesOutEveryKeyTheRunReads(t *testing.T) {
	params := map[string]any{"count": "1"}
	for _, k := range append(ReservedTaskParameters(), RunReadParameters()...) {
		params[k] = "x"
	}
	got, err := TaskAsk("Do it.", params)
	if err != nil {
		t.Fatal(err)
	}
	if want := "Do it.\n\nParameters:\n- count: 1"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}
