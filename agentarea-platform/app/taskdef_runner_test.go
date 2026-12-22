package app

import (
	"strings"
	"testing"

	agentsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/api"
)

func TestAStepsLargeIdsKeepTheirDigits(t *testing.T) {
	got, err := runSteps([]agentsapi.ResolvedTaskStep{{TaskStep: agentsapi.TaskStep{Key: "a"}, Description: "Reply", Parameters: []byte(`{"message_id":1180000000000000123}`)}})
	if err != nil || len(got) != 1 || !strings.Contains(got[0].Ask, "message_id: 1180000000000000123") {
		t.Fatalf("steps = %+v, %v", got, err)
	}
}
