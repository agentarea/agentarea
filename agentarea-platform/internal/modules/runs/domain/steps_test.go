package domain

import (
	"fmt"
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
	long := strings.Repeat("я", lastResultMaxRunes+1)
	for count, want := range map[int]struct{ read, last int }{1: {last: 60_000}, 2: {20_000, 60_000}, 6: {20_000, 60_000}, 20: {6_000, 60_000}} {
		steps := chain(count)
		last := steps[count-1]
		if got := CutStepResult(long, last, steps); strings.Count(got, "я") != want.last || !strings.Contains(got, "[Cut here") {
			t.Errorf("%d steps keep %d characters of the last result, want %d", count, strings.Count(got, "я"), want.last)
		}
		if count == 1 {
			continue
		}
		if got := CutStepResult(long, steps[0], steps); strings.Count(got, "я") != want.read {
			t.Errorf("%d steps keep %d characters of a result, want %d", count, strings.Count(got, "я"), want.read)
		}
	}
	apart := chain(20)
	for i := range apart {
		apart[i].After = nil
	}
	if got := CutStepResult(long, apart[0], apart); strings.Count(got, "я") != 5_000 {
		t.Errorf("20 last steps keep %d characters each", strings.Count(got, "я"))
	}
	if got := CutStepResult("short", apart[0], apart); got != "short" {
		t.Errorf("a short result became %q", got)
	}
}

// chain is count steps, each after the one before it.
func chain(count int) []api.TaskStep {
	steps := make([]api.TaskStep, count)
	for i := range steps {
		if steps[i].Key = fmt.Sprintf("s%d", i); i > 0 {
			steps[i].After = []string{steps[i-1].Key}
		}
	}
	return steps
}

func TestTheResultOfATaskIsWhatItsLastStepsGave(t *testing.T) {
	steps := []api.TaskStep{{Key: "a"}, {Key: "b", Name: "Prices", After: []string{"a"}}, {Key: "c", After: []string{"a"}}}
	done := map[string]StepOutcome{"a": {Result: "from a", Files: []string{"f", "a"}}, "b": {Result: "from b", Files: []string{"f"}}, "c": {Result: "from c"}}
	got, files := StepsResult(steps, done)
	if got != "### b: Prices\n\nfrom b\n\n### c\n\nfrom c" || !slices.Equal(files, []string{"f", "a"}) {
		t.Fatalf("result = %q, files %v", got, files)
	}
	if got, _ := StepsResult(steps[:2], done); got != "from b" {
		t.Fatalf("one last step's result = %q", got)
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
