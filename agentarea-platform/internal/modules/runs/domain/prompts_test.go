package domain

import (
	"strings"
	"testing"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

func TestTheSystemPromptGoesFromThePlatformToTheRun(t *testing.T) {
	role := WithProjectInstructions("Sell politely."+SkillCatalog([]api.Skill{{Name: "prices", Description: "How to quote"}}),
		[]string{"<project name=\"Sales\">\nWrite in Russian.\n</project>"})
	p := Prompt{AgentName: "Seller", Role: role, Contract: "Interaction contract: work alone.", Inputs: "Files are in inputs/.",
		Goal: FirstMessageIsTheTask, Criteria: []string{"a quote", " "}, A2UI: true, Chat: true, StartedAt: time.Date(2026, 12, 27, 9, 30, 0, 0, time.UTC)}
	got := SystemPrompt(p)
	at := 0
	for _, want := range []string{"# How to work", "# Tone and Style", "Interaction contract", "# Progress in the chat", "# A2UI", "You are Seller.",
		"Sell politely.", "- **prices**: How to quote", "Write in Russian.", "started at 2026-12-27 09:30 UTC", "Files are in inputs/.", FirstMessageIsTheTask, "- a quote\n"} {
		i := strings.Index(got[at:], want)
		if i < 0 {
			t.Fatalf("%q is missing or out of order in:\n%s", want, got)
		}
		at += i
	}
	if strings.Contains(got, "\n\n\n") {
		t.Errorf("empty sections leave gaps:\n%s", got)
	}
	other := SystemPrompt(Prompt{AgentName: "Other", Goal: "g", StartedAt: p.StartedAt.Add(time.Hour)})
	if !strings.HasPrefix(other, PlatformRules) || !strings.HasPrefix(got, PlatformRules) {
		t.Error("two runs do not share the platform's rules as a prefix")
	}
}

func TestTheToolsOnDemandComeBeforeTheAgentsRole(t *testing.T) {
	prompt := SystemPrompt(Prompt{AgentName: "Seller", Role: "Sell.\n\n# Your role\n\nQuoted.", Goal: "g", StartedAt: time.Now()})
	got := WithToolsOnDemand([]ModelMessage{{Role: "system", Content: prompt}}, nil, "\n\n## Tools on demand\n- x")[0].Content
	rules, catalog, role := strings.Index(got, "# Tone and Style"), strings.Index(got, "## Tools on demand\n- x\n\n# Your role\n\nYou are Seller."), strings.Index(got, "Sell.")
	if rules < 0 || catalog < rules || role < catalog {
		t.Fatalf("rules at %d, catalog at %d, role at %d in:\n%s", rules, catalog, role, got)
	}
}

func TestOnlyARunOfferedTheWorkspacesFilesReadsThem(t *testing.T) {
	bindings := map[string]api.ToolBinding{}
	var tool []api.ToolDefinition
	for _, name := range []string{"list_org_files", "read_org_file"} {
		bindings[name] = api.ToolBinding{Source: "code", Code: &api.CodeBinding{Namespace: ContextToolset, Method: name}}
		tool = append(tool, api.ToolDefinition{Name: name})
	}
	denied := func(name string) api.Policy { return api.Policy{Tools: &api.ToolsPolicy{Denied: []string{name}}} }
	for name, tc := range map[string]struct {
		cfg  api.RunConfig
		want bool
	}{
		"in the list":  {api.RunConfig{Bindings: bindings, Tools: tool}, true},
		"on demand":    {api.RunConfig{Bindings: bindings, OnDemand: []api.ToolSource{{Tools: tool}}}, true},
		"withheld":     {api.RunConfig{Bindings: bindings}, false},
		"another tool": {api.RunConfig{Tools: tool}, false},
		"no listing":   {api.RunConfig{Bindings: bindings, Tools: tool[1:]}, false},
		"read denied":  {api.RunConfig{Bindings: bindings, Tools: tool, Policy: denied("read_org_file")}, false},
		"list denied":  {api.RunConfig{Bindings: bindings, OnDemand: []api.ToolSource{{Tools: tool}}, Policy: denied("list_org_files")}, false},
	} {
		if got := ReadsOrgFiles(tc.cfg); got != tc.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
