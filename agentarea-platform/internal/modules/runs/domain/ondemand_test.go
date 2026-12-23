package domain

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

// source is a connection of n tools whose descriptions weigh about chars each.
func source(name, kind string, n, chars int) api.ToolSource {
	s := api.ToolSource{Name: name, Kind: kind, Description: "The " + name + " connection."}
	for i := range n {
		s.Tools = append(s.Tools, api.ToolDefinition{Name: fmt.Sprintf("mcp__%s__tool_%d", name, i),
			Description: "Does thing " + fmt.Sprint(i) + ".\n" + strings.Repeat("x", chars),
			Parameters:  map[string]any{"type": "object", "required": []any{"id"}, "properties": map[string]any{"id": map[string]any{"type": "string"}}}})
	}
	return s
}

func withTools(p api.Policy, sources ...api.ToolSource) api.RunConfig {
	cfg := api.RunConfig{Policy: p, Bindings: map[string]api.ToolBinding{}}
	for _, s := range sources {
		cfg.Tools = append(cfg.Tools, s.Tools...)
		for _, t := range s.Tools {
			cfg.Bindings[t.Name] = api.ToolBinding{Source: "code"}
		}
	}
	SetTools(&cfg, sources)
	return cfg
}

func onDemand(cfg api.RunConfig) string {
	var names []string
	for _, s := range cfg.OnDemand {
		names = append(names, s.Name)
	}
	return strings.Join(names, " ")
}

func TestALightToolListStaysWhole(t *testing.T) {
	cfg := withTools(api.Policy{}, source("crm", api.SourceMCP, 10, 1000), source("mail", api.SourceOpenAPI, 10, 1000))
	if len(cfg.OnDemand) != 0 || len(cfg.Tools) != 20 {
		t.Fatalf("on demand %q, %d tools", onDemand(cfg), len(cfg.Tools))
	}
	if OnDemandCatalog(cfg.OnDemand) != "" {
		t.Fatal("the prompt names tools on demand when there are none")
	}
}

func TestTheHeaviestSourcesLeaveTheListUntilItIsLight(t *testing.T) {
	cfg := withTools(api.Policy{}, source("files", api.SourceBuiltin, 20, 1000), source("mail", api.SourceMCP, 5, 1000),
		source("github", api.SourceMCP, 100, 1000), source("streams", api.SourcePlatform, 18, 1000))
	if got := onDemand(cfg); got != "github streams" {
		t.Fatalf("on demand %q", got)
	}
	if len(cfg.Tools) != 25 || len(cfg.Bindings) != 143 {
		t.Fatalf("%d tools, %d bindings", len(cfg.Tools), len(cfg.Bindings))
	}
}

func TestASourceAskedOnDemandLeavesALightList(t *testing.T) {
	api1 := source("weather", api.SourceOpenAPI, 2, 10)
	api1.OnDemand = true
	if got := onDemand(withTools(api.Policy{}, api1, source("crm", api.SourceMCP, 2, 10))); got != "weather" {
		t.Fatalf("on demand %q", got)
	}
}

func TestADeniedToolIsNotOnDemand(t *testing.T) {
	cfg := withTools(api.Policy{Tools: &api.ToolsPolicy{Denied: []string{"mcp__github__tool_1*"}}}, source("github", api.SourceMCP, 100, 1000))
	if _, held := OnDemandTool(&cfg, "mcp__github__tool_1"); held {
		t.Fatal("a denied tool is on demand")
	}
	if _, held := OnDemandTool(&cfg, "mcp__github__tool_2"); !held {
		t.Fatal("an allowed tool is not on demand")
	}
}

func TestTheCatalogFitsHoweverManyToolsThereAre(t *testing.T) {
	few := OnDemandCatalog([]api.ToolSource{source("github", api.SourceMCP, 3, 10)})
	for _, want := range []string{"### github: The github connection.", "- mcp__github__tool_2: Does thing 2."} {
		if !strings.Contains(few, want) {
			t.Fatalf("no %q in %s", want, few)
		}
	}
	for _, n := range []int{158, 400, 3000} {
		if got := OnDemandCatalog([]api.ToolSource{source("a", api.SourceOpenAPI, n, 200), source("b", api.SourceMCP, n, 200)}); len(got) > toolCatalogChars+1000 {
			t.Fatalf("%d tools take %d chars", n, len(got))
		}
	}
}

func TestLoadToolsByNameAndByWords(t *testing.T) {
	sources := []api.ToolSource{source("github", api.SourceMCP, 100, 1000), source("mail", api.SourceMCP, 2, 10)}
	text, matched, unknown := LoadTools(sources, []string{"mcp__mail__tool_0", "mcp__mail__tool_0", "nope"}, "")
	if !slices.Equal(matched, []string{"mcp__mail__tool_0"}) || !slices.Equal(unknown, []string{"nope"}) ||
		!strings.Contains(text, `"required":["id"]`) || !strings.Contains(text, "No tool on demand is named nope") {
		t.Fatalf("matched %v unknown %v: %s", matched, unknown, text)
	}
	if _, matched, _ = LoadTools(sources, nil, "MAIL thing"); len(matched) != 2 {
		t.Fatalf("by words %v", matched)
	}
	text, matched, _ = LoadTools(sources, nil, "github")
	if len(text) > loadedToolsChars+4000 || len(matched) < 10 || !strings.Contains(text, "load them separately") {
		t.Fatalf("%d chars, %d tools", len(text), len(matched))
	}
	if text, _, _ = LoadTools(sources, nil, ""); !strings.HasPrefix(text, "## Tools on demand") {
		t.Fatalf("without arguments: %s", text)
	}
}

func TestACallToolIsTheCallItMakes(t *testing.T) {
	for written, want := range map[string]ToolCall{
		`{"tool_name":"x","arguments":{"page":3,"id":12345678901234567890}}`: {Name: "x", Arguments: `{"page":3,"id":12345678901234567890}`},
		`{"tool_name":" x ","arguments":"{\"page\":3}"}`:                     {Name: "x", Arguments: `{"page":3}`},
		`{"tool_name":"x","state":"closed"}`:                                 {Name: "x", Arguments: `{"state":"closed"}`},
		`{"tool_name":"x"}`:                                                  {Name: "x", Arguments: `{}`},
		`{"tool_name":"x","arguments":null}`:                                 {Name: "x", Arguments: `{}`},
		`{"arguments":{}}`:                                                   {Name: ToolCallTool, Arguments: `{"arguments":{}}`},
		`{"tool_name":"call_tool"}`:                                          {Name: ToolCallTool, Arguments: `{"tool_name":"call_tool"}`},
		`not json`:                                                           {Name: ToolCallTool, Arguments: `not json`},
	} {
		if got := CalledTools([]ToolCall{{Name: ToolCallTool, Arguments: written}})[0]; got != want {
			t.Errorf("%s: %+v, want %+v", written, got, want)
		}
	}
}

// What a model reads of a call is what it wrote, also when the tool was in its list then.
func TestAModelReadsItsCallsOfToolsOnDemandAsCallTool(t *testing.T) {
	said := []ModelMessage{
		{Role: "system", Content: "Be useful."},
		{Role: "assistant", ToolCalls: []ToolCall{{ID: "1", Name: "mcp__github__list", Arguments: `{"page":3}`}, {ID: "2", Name: "shell", Arguments: `{}`}, {ID: "3", Name: ToolCompletion}}},
		{Role: "tool", ToolCallID: "1", Name: "mcp__github__list", Content: "[]"},
		{Role: "tool", ToolCallID: "2", Name: "shell", Content: "ok"},
	}
	list := []api.ToolDefinition{{Name: "shell"}, CallToolTool()}
	got := WithToolsOnDemand(said, list, "\n\n## Tools on demand")
	if got[0].Content != "Be useful.\n\n## Tools on demand" || got[2].Name != ToolCallTool || got[3].Name != "shell" {
		t.Fatalf("read %+v", got)
	}
	if c := got[1].ToolCalls; c[0] != (ToolCall{ID: "1", Name: ToolCallTool, Arguments: `{"tool_name":"mcp__github__list","arguments":{"page":3}}`}) || c[1].Name != "shell" || c[2].Name != ToolCompletion {
		t.Fatalf("calls %+v", c)
	}
	if said[0].Content != "Be useful." || said[1].ToolCalls[0].Name != "mcp__github__list" || said[2].Name != "mcp__github__list" {
		t.Fatalf("the log was changed: %+v", said)
	}
	if back := CalledTools(got[1].ToolCalls); back[0] != said[1].ToolCalls[0] {
		t.Fatalf("back %+v", back)
	}
	if same := WithToolsOnDemand(said, list, ""); same[2].Name != "mcp__github__list" || same[0].Content != "Be useful." {
		t.Fatalf("without tools on demand %+v", same)
	}
	if bare := WithToolsOnDemand(said[1:2], list, "\n\n## Tools on demand"); bare[0].Role != "system" || len(bare) != 2 {
		t.Fatalf("without a system prompt %+v", bare)
	}
}
