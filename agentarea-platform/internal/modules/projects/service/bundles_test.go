package service

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	catalogapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/catalog/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/projects/domain"
)

func TestBundleProjectsLinkAndUnlinkWhatTheDeployManages(t *testing.T) {
	ctx := context.Background()
	a1, a2, mine, skill := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	svc, st, ws, _ := setup(t, map[string]string{a1: "One", a2: "Two", mine: "Mine", skill: "Notes"})
	c := authn.Caller{Principal: authn.Principal{UserID: "u"}, Workspace: ws}
	b := BundleProjects{S: svc}
	desc := "Inbound"
	id, err := b.CreateProject(ctx, c, catalogapi.BundleProjectSpec{Name: "Support", Description: &desc, AgentIDs: []string{a1, a2}, SkillIDs: []string{skill}})
	if err != nil {
		t.Fatal(err)
	}
	if name, ok, err := b.ProjectName(ctx, c, id); !ok || err != nil || name != "Support" {
		t.Fatalf("name = %q %v %v", name, ok, err)
	}
	if err := svc.Link(ctx, callerIn(ws, "u", false), domain.LinkAgent, uuid.MustParse(id), mine); err != nil {
		t.Fatal(err)
	}
	managed := catalogapi.BundleProjectSpec{Name: "Support", AgentIDs: []string{a1, a2}, SkillIDs: []string{skill}}
	instructions := "Be kind"
	if err := b.UpdateProject(ctx, c, id, catalogapi.BundleProjectSpec{Name: "Help", Instructions: &instructions, AgentIDs: []string{a1}}, managed); err != nil {
		t.Fatal(err)
	}
	p, err := svc.Get(ctx, ws, uuid.MustParse(id))
	if err != nil || p.Name != "Help" || p.Description != nil || *p.Instructions != "Be kind" {
		t.Fatalf("project = %+v, %v", p, err)
	}
	l := st.links[id]
	if !reflect.DeepEqual(l.Agents, []string{a1, mine}) || len(l.Skills) != 0 {
		t.Fatalf("links = %+v (the agent linked by hand stays)", l)
	}
	_, err = b.CreateProject(ctx, c, catalogapi.BundleProjectSpec{Name: "Ghost", AgentIDs: []string{uuid.NewString()}})
	var refusal *catalogapi.BundleRefusal
	if !errors.As(err, &refusal) || refusal.Msg != "Agent not found" || len(st.rows) != 1 {
		t.Fatalf("err = %v, rows = %d (a refused create leaves nothing)", err, len(st.rows))
	}
	if err := b.DeleteProject(ctx, c, id); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := b.ProjectName(ctx, c, id); ok || err != nil {
		t.Fatalf("after delete: %v %v", ok, err)
	}
}

// A connection is personal to whoever added it. A redeploy by another member
// who may not use it keeps the link the folder already holds, but cannot link
// it anew.
func TestABundleRedeployKeepsAFolderLinkToSomeoneElsesConnection(t *testing.T) {
	ctx := context.Background()
	theirs, other := uuid.NewString(), uuid.NewString()
	svc, st, ws, _ := setup(t, map[string]string{theirs: "Mail", other: "Calendar"})
	g := &appGraph{graph: newGraph(), rel: map[string]map[string]bool{}}
	svc.d.Graph = g
	b := BundleProjects{S: svc}
	g.allow(authz.CanUseConnection, theirs, other)
	spec := catalogapi.BundleProjectSpec{Name: "Support", MCPInstanceIDs: []string{theirs}}
	id, err := b.CreateProject(ctx, callerIn(ws, "a", false), spec)
	if err != nil {
		t.Fatal(err)
	}
	g.rel = map[string]map[string]bool{}
	writes := &countedLinks{fakeStore: st}
	svc.d.Store = writes
	member := callerIn(ws, "b", false)
	if err := b.UpdateProject(ctx, member, id, spec, spec); err != nil {
		t.Fatalf("a redeploy by another member was refused: %v", err)
	}
	if writes.n != 0 {
		t.Fatalf("the held link was written again %d times (it could bring back one removed since the read)", writes.n)
	}
	wider := catalogapi.BundleProjectSpec{Name: "Support", MCPInstanceIDs: []string{theirs, other}}
	err = b.UpdateProject(ctx, member, id, wider, spec)
	var refusal *catalogapi.BundleRefusal
	if !errors.As(err, &refusal) || refusal.Msg != "Connection not found" {
		t.Fatalf("err = %v (a connection the member may not use was linked)", err)
	}
	if l := st.links[id]; !reflect.DeepEqual(l.Connections, []string{theirs}) {
		t.Fatalf("links = %+v", l)
	}
}

// countedLinks counts the links written.
type countedLinks struct {
	*fakeStore
	n int
}

func (c *countedLinks) Link(ctx context.Context, sess db.Session, k domain.LinkKind, project, child uuid.UUID) error {
	c.n++
	return c.fakeStore.Link(ctx, sess, k, project, child)
}
