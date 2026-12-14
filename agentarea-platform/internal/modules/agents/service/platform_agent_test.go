package service

import (
	"context"
	"errors"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/domain"
)

type platformGraph struct {
	*clientFakeGraph
	written []authz.Tuple
}

func (g *platformGraph) Write(ctx context.Context, writes, deletes []authz.Tuple) error {
	g.written = append(g.written, writes...)
	return g.clientFakeGraph.Write(ctx, writes, deletes)
}

// An admin's first list creates the workspace's AgentArea agent, first in the
// list, runnable by every member; it is never archived, and a non-admin's
// list does not create it.
func TestPlatformAgentIsCreatedOnceAndCannotBeArchived(t *testing.T) {
	ctx := context.Background()
	d, fg, _, c := clientSetup(t)
	g := &platformGraph{clientFakeGraph: fg}
	admin := false
	s := New(Deps{DB: d, Graph: g, Presence: clientFakePresence{},
		Admin: func(context.Context) error {
			if admin {
				return nil
			}
			return errors.New("not an admin")
		}})
	if _, err := s.Create(ctx, c, Create{Name: "Helper", AgentType: "stateless"}); err != nil {
		t.Fatal(err)
	}

	vs, err := s.List(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 1 || vs[0].Platform {
		t.Fatalf("a member's list made the platform agent: %+v", vs)
	}

	admin = true
	for range 2 {
		if vs, err = s.List(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	id := PlatformAgentID(c.Workspace.ID())
	if len(vs) != 2 || vs[0].Agent.ID != id || !vs[0].Platform || vs[0].Agent.Name != "AgentArea" || !vs[0].CanInvoke {
		t.Fatalf("list %+v", vs)
	}
	if got := createAgents(t, s, d, c); len(got) != 2 {
		t.Fatalf("a second list made another platform agent: %d agents", len(got))
	}
	members := authz.Tuple{User: authz.ObjectRef(authz.TypeWorkspace, c.Workspace.ID()) + "#members",
		Relation: authz.RelInvoker, Object: authz.ObjectRef(authz.TypeResource, id)}
	found := false
	for _, w := range g.written {
		found = found || w == members
	}
	if !found {
		t.Fatalf("members may not run it: %+v", g.written)
	}
	for _, tool := range vs[0].Tools {
		if tool.Type != domain.ToolCode {
			t.Fatalf("tool %+v", tool)
		}
	}

	if err := s.Archive(ctx, c, id); !errors.Is(err, ErrPlatformAgent) {
		t.Fatalf("archive: %v", err)
	}
}
