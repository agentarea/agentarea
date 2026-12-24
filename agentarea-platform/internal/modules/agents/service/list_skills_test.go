package service

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

// The list names each agent's skills as the agent's own read does, so a
// skill's page can say who has it.
func TestListNamesEachAgentsSkills(t *testing.T) {
	ctx := context.Background()
	d, _, s, c := clientSetup(t)
	with, err := s.Create(ctx, c, Create{Name: "With", AgentType: "stateless"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create(ctx, c, Create{Name: "Without", AgentType: "stateless"}); err != nil {
		t.Fatal(err)
	}
	skill := uuid.NewString()
	clientExec(t, d, c.Workspace, `INSERT INTO skills (id, name, slug, source_type, network_scope, workspace_id, created_by, created_at, updated_at)
		VALUES ($1, 'seo', 'seo', 'content', 'private', $2, 'u1', now(), now())`, skill, c.Workspace.ID())
	clientExec(t, d, c.Workspace, `INSERT INTO agent_skills (agent_id, skill_id, created_at) VALUES ($1, $2, now())`, with.Agent.ID, skill)

	vs, err := s.List(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range vs {
		if v.Agent.Name != "With" {
			if len(v.Agent.Skills) != 0 {
				t.Errorf("%s has skills %+v", v.Agent.Name, v.Agent.Skills)
			}
			continue
		}
		if len(v.Agent.Skills) != 1 || v.Agent.Skills[0].ID != skill || v.Agent.Skills[0].Name != "seo" {
			t.Errorf("skills of %s = %+v", v.Agent.Name, v.Agent.Skills)
		}
	}
	if len(vs) != 2 {
		t.Fatalf("%d agents listed", len(vs))
	}
}
