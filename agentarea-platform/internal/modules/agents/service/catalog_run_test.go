package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/api"
	catalogapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/catalog/api"
	govapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/governance/api"
)

type runBindConnections struct {
	createFakeConnections
	bound   map[string]string
	refused []bool
}

func (f *runBindConnections) BindName(_ context.Context, _ authn.Caller, name, kind string, refuseUnbound bool) (string, error) {
	f.refused = append(f.refused, refuseUnbound)
	return f.bound[kind+":"+name], nil
}

type runPolicyBy struct {
	runFakePolicy
	users []string
	deny  bool
}

func (p *runPolicyBy) RequireAllowed(_ context.Context, c authn.Caller, _, _ string) error {
	p.users = append(p.users, c.UserID)
	if p.deny {
		return &govapi.InstallRefusedError{Reason: "community registries are not allowed"}
	}
	return nil
}

func TestCatalogDefinitionRunsAnUninstalledCatalogAgentFromItsDefinition(t *testing.T) {
	ctx := context.Background()
	_, _, s, c := clientSetup(t)
	conns := &runBindConnections{bound: map[string]string{"mcp:github": "11111111-2222-3333-4444-555555555555", "mcp:petstore": "66666666-2222-3333-4444-555555555555"}}
	s.UseConnections(conns)
	item := agentItem("Researcher", `{"instruction":"Find things","description":"From spec","planning":true,
		"tools":[{"type":"mcp","name":"github"},{"type":"code","name":"agentarea/files"},{"type":"openapi","name":"petstore"}]}`)
	items := &agentFakeItems{agents: map[string]catalogapi.CatalogItem{item.ID: item}}
	policy := &runPolicyBy{}
	x := CatalogRun{S: s, Items: items, Policy: policy}

	def, err := x.CatalogDefinition(ctx, c.Workspace, "starter", item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if def.ID != item.ID || def.Name != "Researcher" || def.Instruction != "Find things" || def.Description != "From spec" ||
		!def.Planning || def.AgentType != "stateless" || def.ModelID != "" || def.Archived || def.RegistryItemID != item.ID || len(def.Skills) != 0 {
		t.Fatalf("definition %+v", def)
	}
	// An API connection named in the spec binds to an API connection only,
	// never to the MCP server of that name (ADR-0071).
	if len(def.Tools) != 3 || def.Tools[0].Name != "11111111-2222-3333-4444-555555555555" || def.Tools[1].Name != "agentarea/files" || def.Tools[2].Name != "petstore" {
		t.Fatalf("tools %+v", def.Tools)
	}
	if len(conns.refused) != 2 || conns.refused[0] || conns.refused[1] {
		t.Fatalf("binding refused unbound names: %v", conns.refused)
	}
	if len(policy.users) != 1 || policy.users[0] != "starter" {
		t.Fatalf("policy asked for %v", policy.users)
	}
	if len(items.marked) != 0 {
		t.Fatalf("a run installed the agent: %v", items.marked)
	}

	if _, err := x.CatalogDefinition(ctx, c.Workspace, "starter", uuid.NewString()); !errors.Is(err, api.ErrNotFound) {
		t.Fatalf("unknown item: %v", err)
	}
	if _, err := x.CatalogDefinition(ctx, c.Workspace, "starter", "not-a-uuid"); !errors.Is(err, api.ErrNotFound) {
		t.Fatalf("not an id: %v", err)
	}
	policy.deny = true
	_, err = x.CatalogDefinition(ctx, c.Workspace, "starter", item.ID)
	var refused *api.AgentRefusedError
	if !errors.As(err, &refused) || refused.Msg != "Install refused by policy: community registries are not allowed" {
		t.Fatalf("refused: %v", err)
	}
}
