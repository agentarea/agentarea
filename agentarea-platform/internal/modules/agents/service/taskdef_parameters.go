package service

import (
	"encoding/json"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/domain"
	runsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

// TaskParametersProblem is why a saved task or a step cannot keep params, "" when it can.
func TaskParametersProblem(params wirejson.Object) string {
	keys := make([]string, len(params))
	for i, m := range params {
		keys[i] = m.Key
	}
	if msg := domain.TaskDefCheckParameters(keys, params.Get); msg != "" {
		return msg
	}
	raw, err := wirejson.Marshal(params, wirejson.Compact)
	if err != nil {
		return "parameters must be JSON"
	}
	var plain map[string]any
	if err := json.Unmarshal(raw, &plain); err != nil {
		return "parameters must be JSON"
	}
	return runsapi.ConnectionToolsProblem(plain)
}
