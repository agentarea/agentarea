package api

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// TaskMaxSteps bounds the steps of one task.
const TaskMaxSteps = 20

// TaskStep is one step of a task, run once every step in After has finished: either the saved task
// TaskDefinitionID, or AgentID asked Description. Steps that wait for nothing unfinished run at the
// same time. What the steps no other runs after give is the task's result.
type TaskStep struct {
	Key              string `json:"key"`
	TaskDefinitionID string `json:"task_definition_id,omitempty"`
	AgentID          string `json:"agent_id,omitempty"`
	Description      string `json:"description,omitempty"`
	// Parameters is a parameters object, nil for none.
	Parameters json.RawMessage `json:"parameters,omitempty"`
	Acceptance *TaskAcceptance `json:"acceptance,omitempty"`
	After      []string        `json:"after,omitempty"`
}

// ResolvedTaskStep is a step with what it runs: its saved task's, as that stands now, or its own.
type ResolvedTaskStep struct {
	TaskStep
	Name, Description string
	AgentID           string
	AgentName         string
	Parameters        json.RawMessage
	Acceptance        *TaskAcceptance
}

// DecodeTaskSteps reads the stored steps; nil for none.
func DecodeTaskSteps(raw []byte) ([]TaskStep, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var steps []TaskStep
	if err := json.Unmarshal(raw, &steps); err != nil {
		return nil, err
	}
	return steps, nil
}

var stepKey = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

// TaskStepsProblem is why steps cannot run, "" when they can: every key is well formed and used
// once, After names other steps of the task, and no step waits for itself.
func TaskStepsProblem(steps []TaskStep) string {
	if len(steps) > TaskMaxSteps {
		return fmt.Sprintf("a task has at most %d steps", TaskMaxSteps)
	}
	after := make(map[string][]string, len(steps))
	for _, s := range steps {
		if !stepKey.MatchString(s.Key) {
			return fmt.Sprintf("step key '%s' must be 1 to 63 lower-case letters, digits, '-' or '_', starting with a letter or digit", s.Key)
		}
		if _, taken := after[s.Key]; taken {
			return fmt.Sprintf("two steps have the key '%s'", s.Key)
		}
		after[s.Key] = s.After
	}
	for _, s := range steps {
		for _, k := range s.After {
			if _, ok := after[k]; !ok {
				return fmt.Sprintf("step '%s' runs after '%s', which is not a step of this task", s.Key, k)
			}
		}
	}
	const visiting, settled = 1, 2
	state := map[string]int{}
	var path []string
	var cycle func(k string) string
	cycle = func(k string) string {
		path = append(path, k)
		defer func() { path = path[:len(path)-1] }()
		state[k] = visiting
		for _, before := range after[k] {
			if state[before] == visiting {
				return fmt.Sprintf("steps wait for each other: %s -> %s", strings.Join(path, " -> "), before)
			}
			if state[before] == settled {
				continue
			}
			if msg := cycle(before); msg != "" {
				return msg
			}
		}
		state[k] = settled
		return ""
	}
	for _, s := range steps {
		if state[s.Key] == 0 {
			if msg := cycle(s.Key); msg != "" {
				return msg
			}
		}
	}
	return ""
}
