package domain

import (
	"slices"
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

func TestReadyStepsWaitForAllTheyComeAfter(t *testing.T) {
	steps := []api.TaskStep{{Key: "join", After: []string{"a", "b"}}, {Key: "a"}, {Key: "b"}}
	done := map[string]StepOutcome{}
	if got := ReadySteps(steps, nil, done); !slices.Equal(got, []int{1, 2}) {
		t.Fatalf("at the start: %v", got)
	}
	started := map[string]bool{"a": true, "b": true}
	done["a"] = StepOutcome{}
	if got := ReadySteps(steps, started, done); len(got) != 0 {
		t.Fatalf("join waits for b: %v", got)
	}
	done["b"] = StepOutcome{}
	if got := ReadySteps(steps, started, done); !slices.Equal(got, []int{0}) {
		t.Fatalf("both done: %v", got)
	}
}

func TestAStepIsToldOnlyTheResultsItComesAfter(t *testing.T) {
	steps := []api.TaskStep{{Key: "a", Name: "A"}, {Key: "b", Name: "B"}, {Key: "c", Ask: "Join", After: []string{"b"}}}
	done := map[string]StepOutcome{"a": {Result: "from a"}, "b": {Result: "from b"}}
	msg := StepMessage("The whole", steps[2], steps, done)
	if !strings.HasPrefix(msg, "Join") || !strings.Contains(msg, "The whole") || strings.Contains(msg, "from a") || !strings.Contains(msg, "from b") {
		t.Fatalf("message = %.300s", msg)
	}
}

func TestAllTheResultsOfATaskFitTogether(t *testing.T) {
	long := strings.Repeat("я", stepResultMaxRunes+1)
	for steps, want := range map[int]int{1: 20_000, 6: 20_000, 20: 6_000} {
		if got := CutStepResult(long, steps); strings.Count(got, "я") != want || !strings.Contains(got, "[Cut here") {
			t.Errorf("%d steps keep %d characters of a result, want %d", steps, strings.Count(got, "я"), want)
		}
	}
	if got := CutStepResult("short", 20); got != "short" {
		t.Errorf("a short result became %q", got)
	}
}

func TestAStatusStoresHowFarTheStepsGot(t *testing.T) {
	o := OutcomeOf(StatusUpdate{Status: "failed", Steps: &StepsState{Done: map[string]StepOutcome{"a": {Result: "r\x00", TaskID: "t", Files: []string{"f"}}}}})
	got, _ := Storable(o.MetadataPatch).(map[string]any)[StepsStateMetadataKey].(map[string]any)
	a, _ := got["done"].(map[string]any)["a"].(map[string]any)
	if got["complete"] != false || a["result"] != "r�" || a["task_id"] != "t" {
		t.Fatalf("patch = %v", got)
	}
	if _, ok := OutcomeOf(StatusUpdate{Status: "failed"}).MetadataPatch[StepsStateMetadataKey]; ok {
		t.Fatal("a run without steps stores a state for them")
	}
}
