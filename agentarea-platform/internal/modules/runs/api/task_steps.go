package api

import "encoding/json"

// StepsMetadataKey is the task metadata key a run's steps are stored under.
const StepsMetadataKey = "steps"

// StepInheritedMetadata are the metadata keys a step's task takes over from the task it is part of:
// the project it works in and the files that came with it.
func StepInheritedMetadata() []string { return []string{"project_id", "workspace_attachments"} }

// TaskStep is one step of a task as its run carries it, as it was when the run started. It runs
// once every step in After has finished.
type TaskStep struct {
	Key string `json:"key"`
	// Name is the saved task's the step runs, else its key.
	Name string `json:"name"`
	// DefinitionID is the saved task the step runs; "" for a step with an agent and text of its own.
	DefinitionID string `json:"definition_id,omitempty"`
	AgentID      string `json:"agent_id"`
	AgentName    string `json:"agent_name"`
	// Ask is the step's text with its parameters under it (TaskAsk).
	Ask        string         `json:"ask"`
	Parameters map[string]any `json:"parameters,omitempty"`
	After      []string       `json:"after,omitempty"`
	// Acceptance is the check of the step's result; nil for none.
	Acceptance *Acceptance `json:"acceptance,omitempty"`
}

// SavedTask is a saved task an agent has as a tool: what its agent is asked, and its steps when it
// is made of some.
type SavedTask struct {
	Work  TaskStep   `json:"work"`
	Steps []TaskStep `json:"steps,omitempty"`
}

// StepsMetadata is the steps as task metadata carries them.
func StepsMetadata(steps []TaskStep) (any, error) {
	raw, err := json.Marshal(steps)
	if err != nil {
		return nil, err
	}
	var out any
	err = json.Unmarshal(raw, &out)
	return out, err
}

// StepsOf reads a run's steps from its task metadata; nil for none.
func StepsOf(metadata map[string]any) ([]TaskStep, error) {
	v, ok := metadata[StepsMetadataKey]
	if !ok || v == nil {
		return nil, nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var steps []TaskStep
	err = json.Unmarshal(raw, &steps)
	return steps, err
}
