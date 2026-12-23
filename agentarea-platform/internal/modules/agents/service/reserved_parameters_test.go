package service

import (
	"slices"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/domain"
	runsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

func TestASavedTaskRefusesTheParametersRunsReserves(t *testing.T) {
	if got, want := domain.TaskDefReservedParameters(), runsapi.ReservedTaskParameters(); !slices.Equal(got, want) {
		t.Fatalf("saved tasks refuse %v, runs reserves %v", got, want)
	}
}
