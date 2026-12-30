package service

import (
	"testing"

	openapi "github.com/agentarea/agentarea/agentarea-platform/api/openapi/agents"
)

func TestEveryToolsetIsInAPackOfTheContract(t *testing.T) {
	for _, ts := range (CodeCatalogue{}).Metadata() {
		if ts.Name == llmToolset {
			if ts.Group != nil {
				t.Errorf("%s cannot be saved without models, yet pack %q turns it on", ts.Name, *ts.Group)
			}
			continue
		}
		if ts.Group == nil || !openapi.ToolResponseGroup(*ts.Group).Valid() {
			t.Errorf("%s is in no pack of the contract", ts.Name)
		}
	}
}
