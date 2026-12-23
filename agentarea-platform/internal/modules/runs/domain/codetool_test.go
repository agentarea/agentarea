package domain

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

func schema(t *testing.T, s string) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestASchemaIsWrittenAsTypeScript(t *testing.T) {
	for _, c := range []struct{ schema, short, full string }{
		{`{"type":"object","properties":{}}`, "", ""},
		{`{"type":"object","properties":{"q":{"type":"string","description":"What to find.\nMore."},"limit":{"type":"integer"}},"required":["q"]}`,
			"args: { q: string; limit?: number }", "args: { q: string /* What to find. */; limit?: number }"},
		{`{"type":"object","properties":{"status":{"enum":["open","won"]},"tags":{"type":"array","items":{"type":["string","null"]}}}}`,
			`args?: { status?: "open" | "won"; tags?: (string | null)[] }`, `args?: { status?: "open" | "won"; tags?: (string | null)[] }`},
		{`{"type":"object","properties":{"to":{"$ref":"#/$defs/Who"},"x-y":{"anyOf":[{"type":"number"},{"type":"integer"},{"type":"null"}]}},"$defs":{"Who":{"type":"object","properties":{"email":{"type":"string"},"at":{"type":"object","properties":{"z":{"type":"object","properties":{"deep":{"type":"string"}}}}}},"required":["email"]}}}`,
			`args?: { to?: { email: string; at?: Record<string, any> }; "x-y"?: number | null }`,
			`args?: { to?: { email: string; at?: { z?: { deep?: string } } }; "x-y"?: number | null }`},
		{`{"type":"object","properties":{"node":{"$ref":"#/$defs/N"}},"$defs":{"N":{"$ref":"#/$defs/N"}}}`, "args?: { node?: any }", "args?: { node?: any }"},
		{`{"type":"object","additionalProperties":true}`, "args?: Record<string, any>", "args?: Record<string, any>"},
	} {
		s := schema(t, c.schema)
		if got := argsType(s, false); got != c.short {
			t.Errorf("short %s\n got %s", c.short, got)
		}
		if got := argsType(s, true); got != c.full {
			t.Errorf("full %s\n got %s", c.full, got)
		}
	}
}

func codeConfig(tools int) *api.RunConfig {
	run := api.ToolDefinition{Name: "code", Description: "Run code."}
	cfg := &api.RunConfig{
		Tools:         []api.ToolDefinition{{Name: "web_search"}, run},
		Bindings:      map[string]api.ToolBinding{"code": {Source: "code", Code: &api.CodeBinding{Namespace: CodeToolset, Method: "run"}}},
		ToolProviders: []api.ToolProvider{{Name: "agentarea/code", ProviderType: "code", Tools: []api.ToolDefinition{run}}},
	}
	crm := api.ToolProvider{Name: "crm", ProviderType: "mcp", Namespace: "crm"}
	for i := range tools {
		d := api.ToolDefinition{Name: fmt.Sprintf("mcp__crm__tool-%d", i), Description: "Does thing " + strings.Repeat("x", 60),
			Parameters: map[string]any{"type": "object", "properties": map[string]any{"id": map[string]any{"type": "integer"}}, "required": []any{"id"}}}
		cfg.Bindings[d.Name] = api.ToolBinding{Source: "mcp", PolicyNames: []string{"conn:c1:" + fmt.Sprint(i)}, MCP: &api.MCPBinding{InstanceID: "c1"}}
		crm.Tools = append(crm.Tools, d)
		cfg.Tools = append(cfg.Tools, d)
	}
	cfg.ToolProviders = append(cfg.ToolProviders, crm)
	return cfg
}

func names(ts []api.ToolDefinition) string {
	var out []string
	for _, t := range ts {
		out = append(out, t.Name)
	}
	return strings.Join(out, " ")
}

func TestConnectionsMoveFromTheModelsToolsIntoCode(t *testing.T) {
	cfg := codeConfig(3)
	app := cfg.Bindings["mcp__crm__tool-2"]
	app.MCP = &api.MCPBinding{InstanceID: "c1", OpensApp: "board"}
	cfg.Bindings["mcp__crm__tool-2"] = app
	cfg.SearchableTools = []api.SearchableTool{{Name: "mcp__crm__tool-0"}}
	cfg.Policy.Approval = &api.ApprovalPolicy{EscalationRules: []string{"conn:c1:1"}}
	MoveToCode(cfg)
	if got := names(cfg.Tools); got != "web_search code mcp__crm__tool-2" {
		t.Fatalf("tools %s", got)
	}
	if len(cfg.SearchableTools) != 0 || len(cfg.ToolProviders) != 2 || names(cfg.ToolProviders[1].Tools) != "mcp__crm__tool-2" {
		t.Fatalf("searchable %v providers %+v", cfg.SearchableTools, cfg.ToolProviders)
	}
	if len(cfg.Code) != 1 || len(cfg.Code[0].Tools) != 2 || cfg.Code[0].Tools[1].Method != "tool_1" ||
		!strings.HasPrefix(cfg.Code[0].Tools[1].Type, "tools.crm.tool_1(args: { id: number }): Promise<any> // needs a person's approval; Does thing") {
		t.Fatalf("code %+v", cfg.Code)
	}
	if d := cfg.Tools[1].Description; !strings.Contains(d, "tools.crm (2)\ntool_0(args: { id: number }) // Does thing") {
		t.Fatalf("description %s", d)
	}
	if !CodeOffers(cfg, "mcp__crm__tool-0") || CodeOffers(cfg, "mcp__crm__tool-2") || CodeOffers(cfg, "web_search") {
		t.Fatal("offers")
	}
}

func TestADeniedToolIsNotOfferedToCode(t *testing.T) {
	cfg := codeConfig(2)
	cfg.Policy.Tools = &api.ToolsPolicy{Denied: []string{"conn:c1:0"}}
	MoveToCode(cfg)
	if CodeOffers(cfg, "mcp__crm__tool-0") || !CodeOffers(cfg, "mcp__crm__tool-1") {
		t.Fatalf("code %+v", cfg.Code)
	}
}

func TestAnAgentWithoutTheCodeToolOrWithoutConnectionsIsAsBefore(t *testing.T) {
	cfg := codeConfig(2)
	delete(cfg.Bindings, "code")
	MoveToCode(cfg)
	if cfg.Code != nil || len(cfg.Tools) != 4 {
		t.Fatalf("cfg %+v", cfg)
	}
	cfg = codeConfig(0)
	MoveToCode(cfg)
	if names(cfg.Tools) != "web_search" || len(cfg.ToolProviders) != 0 {
		t.Fatalf("a code tool with nothing to call: %s", names(cfg.Tools))
	}
}

// The catalog is what the code tool costs on every model call: it stays within its bound
// whatever the connections have.
func TestTheCatalogShrinksAsConnectionsGrow(t *testing.T) {
	for _, c := range []struct {
		tools int
		want  string
	}{{50, "tool_49(args: { id: number })"}, {300, "tool_298, tool_299"}, {3000, "tools.crm (3000): tool_0, tool_1"}} {
		cfg := codeConfig(c.tools)
		MoveToCode(cfg)
		d := cfg.Tools[1].Description
		if !strings.Contains(d, c.want) || len(d) > codeCatalogChars+500 {
			t.Errorf("%d tools: %d chars, %.300s", c.tools, len(d), d)
		}
	}
}
