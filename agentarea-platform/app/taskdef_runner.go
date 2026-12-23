package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	agentsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/api"
	agentsservice "github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/service"
	runsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

// lateTaskDefRunner is runs' definition launcher for agents, which is built first.
type lateTaskDefRunner struct{ m *moduleSet }

var _ agentsservice.TaskDefRunner = lateTaskDefRunner{}

func (t lateTaskDefRunner) Start(ctx context.Context, c authn.Caller, run agentsservice.TaskDefRun) (any, error) {
	params := make(map[string]any, len(run.Parameters))
	for _, m := range run.Parameters {
		params[m.Key] = m.Value
	}
	in := runsapi.DefinitionRun{
		DefinitionID: run.DefinitionID, AgentID: run.AgentID, Description: run.Description,
		Parameters: params, CreatedVia: run.CreatedVia,
	}
	if run.Acceptance != nil {
		in.Acceptance = &runsapi.Acceptance{AgentID: run.Acceptance.AgentID, Repairs: run.Acceptance.Repairs}
	}
	var err error
	if in.Steps, err = runSteps(run.Steps); err != nil {
		return nil, err
	}
	return t.m.runsSurface.DefinitionRuns().StartDefinition(ctx, c, in)
}

// runSteps are a task's steps as a run carries them: what each asks now.
func runSteps(steps []agentsapi.ResolvedTaskStep) ([]runsapi.TaskStep, error) {
	out := make([]runsapi.TaskStep, len(steps))
	for i, s := range steps {
		var params map[string]any
		if len(s.Parameters) > 0 {
			// A 64-bit id among them keeps its digits in what the step is asked.
			dec := json.NewDecoder(bytes.NewReader(s.Parameters))
			dec.UseNumber()
			if err := dec.Decode(&params); err != nil {
				return nil, fmt.Errorf("step %s: parameters: %w", s.Key, err)
			}
		}
		ask, err := runsapi.TaskAsk(s.Description, params)
		if err != nil {
			return nil, fmt.Errorf("step %s: %w", s.Key, err)
		}
		out[i] = runsapi.TaskStep{Key: s.Key, Name: s.Name, DefinitionID: s.TaskDefinitionID, AgentID: s.AgentID, AgentName: s.AgentName,
			Ask: ask, Parameters: params, After: s.After}
		if s.Acceptance != nil {
			out[i].Acceptance = &runsapi.Acceptance{AgentID: s.Acceptance.AgentID, Repairs: s.Acceptance.Repairs}
		}
	}
	return out, nil
}
