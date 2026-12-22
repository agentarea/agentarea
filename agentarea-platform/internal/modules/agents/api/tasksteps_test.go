package api

import (
	"fmt"
	"strings"
	"testing"
)

func TestTaskStepsProblem(t *testing.T) {
	step := func(key string, after ...string) TaskStep { return TaskStep{Key: key, After: after} }
	var many []TaskStep
	for i := range TaskMaxSteps + 1 {
		many = append(many, step(fmt.Sprintf("s%d", i)))
	}
	for _, c := range []struct {
		name  string
		steps []TaskStep
		want  string
	}{
		{"none", nil, ""},
		{"a diamond", []TaskStep{step("join", "left", "right"), step("left", "first"), step("right", "first"), step("first")}, ""},
		{"too many", many, "at most 20 steps"},
		{"bad key", []TaskStep{step("My step")}, "step key 'My step'"},
		{"no key", []TaskStep{step("")}, "step key ''"},
		{"key twice", []TaskStep{step("a"), step("a")}, "two steps have the key 'a'"},
		{"unknown step", []TaskStep{step("a", "ghost")}, "step 'a' runs after 'ghost'"},
		{"itself", []TaskStep{step("a", "a")}, "a -> a"},
		{"a cycle", []TaskStep{step("x"), step("a", "c"), step("b", "a"), step("c", "x", "b")}, "a -> c -> b -> a"},
	} {
		got := TaskStepsProblem(c.steps)
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
