package service

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/store"
)

// tupleGraph holds tuples and answers a can_<bit> check by the subject's own <bit> tuple.
type tupleGraph struct {
	mu     sync.Mutex
	tuples map[authz.Tuple]bool
	writes int
}

func newTupleGraph() *tupleGraph { return &tupleGraph{tuples: map[authz.Tuple]bool{}} }

var tupleBits = map[string]string{authz.CanRead: authz.RelReader, authz.CanWrite: authz.RelWriter,
	authz.CanManage: authz.RelManager, authz.CanInvoke: authz.RelInvoker}

func (g *tupleGraph) Check(_ context.Context, subject, relation, objectType, id string) (bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.tuples[authz.Tuple{User: subject, Relation: tupleBits[relation], Object: authz.ObjectRef(objectType, id)}], nil
}

func (g *tupleGraph) BatchCheck(ctx context.Context, items []authz.CheckItem) ([]bool, error) {
	out := make([]bool, len(items))
	for i, it := range items {
		out[i], _ = g.Check(ctx, it.Subject, it.Relation, it.ObjectType, it.ObjectID)
	}
	return out, nil
}

// ListObjects is never called: agents lists by asking about each row (ADR-0070).
func (g *tupleGraph) ListObjects(context.Context, string, string, string) ([]string, error) {
	return nil, errors.New("the agents service does not list the graph")
}

func (g *tupleGraph) Write(_ context.Context, writes, deletes []authz.Tuple) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, t := range writes {
		g.tuples[t] = true
		g.writes++
	}
	for _, t := range deletes {
		delete(g.tuples, t)
	}
	return nil
}

func (g *tupleGraph) has(t authz.Tuple) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.tuples[t]
}

func delegateTo(id string) domain.Tool {
	return domain.Tool{Type: domain.ToolAgent, Name: "helper-" + id[:4], Settings: &domain.Settings{AgentID: &id}}
}

func TestConfiguringADelegateTheCallerMayNotRunIsRefused(t *testing.T) {
	ctx := context.Background()
	g := newTupleGraph()
	s := New(Deps{Graph: g})
	ws, _ := scope.NewWorkspace(uuid.NewString(), "")
	c := authn.Caller{Principal: authn.Principal{UserID: "u1"}, Workspace: ws}
	agent, delegate := uuid.NewString(), uuid.NewString()
	tools := []domain.Tool{delegateTo(delegate)}

	var refused *PermissionError
	if err := s.requireDelegates(ctx, c, agent, tools, nil); !errors.As(err, &refused) || !strings.Contains(refused.Msg, delegate) {
		t.Fatalf("a delegate the caller may not run: %v", err)
	}
	if err := s.requireDelegates(ctx, c, agent, tools, tools); err != nil {
		t.Fatalf("a delegate already configured is not asked again: %v", err)
	}
	g.tuples[authz.Tuple{User: authz.UserSubject("u1"), Relation: authz.RelInvoker, Object: authz.ObjectRef(authz.TypeResource, delegate)}] = true
	if err := s.requireDelegates(ctx, c, agent, tools, nil); err != nil {
		t.Fatalf("a delegate the caller may run: %v", err)
	}
	remote := "https://peer.example.com"
	far := domain.Tool{Type: domain.ToolAgent, Name: "far", Settings: &domain.Settings{A2AURL: &remote}}
	if err := s.requireDelegates(ctx, c, agent, []domain.Tool{far, delegateTo(agent)}, nil); err != nil {
		t.Fatalf("a remote delegate or the agent itself: %v", err)
	}
}

func TestDelegateGrantsFollowTheTools(t *testing.T) {
	ctx := context.Background()
	g := newTupleGraph()
	s := New(Deps{Graph: g})
	agent, b, c := uuid.NewString(), uuid.NewString(), uuid.NewString()
	grant := func(id string) authz.Tuple { return authz.DelegateGrant(agent, id) }
	both := []domain.Tool{delegateTo(b), delegateTo(c), delegateTo(agent)}

	if err := s.syncDelegates(ctx, agent, both, nil); err != nil {
		t.Fatal(err)
	}
	if !g.has(grant(b)) || !g.has(grant(c)) || len(g.tuples) != 2 {
		t.Fatalf("configured delegates: %v", g.tuples)
	}
	if grant(b) != (authz.Tuple{User: authz.AgentSubject(agent), Relation: authz.RelInvoker, Object: authz.ObjectRef(authz.TypeResource, b)}) {
		t.Fatalf("grant %v", grant(b))
	}
	self := authz.Tuple{User: authz.AgentSubject(agent), Relation: authz.RelInvoker, Object: authz.ObjectRef(authz.TypeResource, agent)}
	g.tuples[self] = true
	if err := s.syncDelegates(ctx, agent, []domain.Tool{delegateTo(c)}, both); err != nil {
		t.Fatal(err)
	}
	if g.has(grant(b)) || !g.has(grant(c)) || !g.has(self) {
		t.Fatalf("after removing a delegate: %v", g.tuples)
	}
	if err := s.syncDelegates(ctx, agent, nil, []domain.Tool{delegateTo(c)}); err != nil {
		t.Fatal(err)
	}
	if g.has(grant(c)) || !g.has(self) {
		t.Fatalf("after the agent is gone: %v", g.tuples)
	}
}

type delegateRows []store.GraphAgent

func (r delegateRows) AllForGraph(context.Context, db.Querier) ([]store.GraphAgent, error) {
	return r, nil
}

func TestDelegateInvokersMigrationGrantsExistingDelegates(t *testing.T) {
	ctx := context.Background()
	ws, other := uuid.NewString(), uuid.NewString()
	a, b, foreign := uuid.NewString(), uuid.NewString(), uuid.NewString()
	toolsOf := func(ids ...string) []byte {
		tools := make([]domain.Tool, len(ids))
		for i, id := range ids {
			tools[i] = delegateTo(id)
		}
		raw, err := StoredJSON(tools)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	rows := delegateRows{
		{ID: a, WorkspaceID: ws, Tools: toolsOf(b, foreign, a, uuid.NewString())},
		{ID: b, WorkspaceID: ws, Tools: []byte("not json")},
		{ID: foreign, WorkspaceID: other, Tools: nil},
	}
	g := newTupleGraph()
	opened := 0
	provider := func(context.Context) (authz.Graph, error) { opened++; return graphOf{g}, nil }
	step := DelegateInvokersMigration(rows, slog.New(slog.DiscardHandler))
	if err := authz.CheckMigrations([]authz.GraphMigration{step}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := step.Apply(ctx, nil, provider); err != nil {
			t.Fatal(err)
		}
	}
	if len(g.tuples) != 1 || !g.has(authz.DelegateGrant(a, b)) || g.writes != 1 {
		t.Fatalf("granted %v in %d writes", g.tuples, g.writes)
	}
	opened = 0
	if err := DelegateInvokersMigration(delegateRows{{ID: b, WorkspaceID: ws}}, slog.New(slog.DiscardHandler)).Apply(ctx, nil, provider); err != nil || opened != 0 {
		t.Fatalf("no delegate opened the graph %d times: %v", opened, err)
	}
}

// graphOf is a tupleGraph as a whole authz.Graph; a write of a tuple it holds fails as OpenFGA's does.
type graphOf struct{ *tupleGraph }

func (g graphOf) Write(ctx context.Context, writes, deletes []authz.Tuple) error {
	for _, t := range writes {
		if g.has(t) {
			return &authz.ResponseError{Op: "write", Status: 400, Body: "cannot write a tuple which already exists"}
		}
	}
	return g.tupleGraph.Write(ctx, writes, deletes)
}

func (graphOf) ListObjects(context.Context, string, string, string) ([]string, error) {
	return nil, nil
}

func (graphOf) Read(context.Context, authz.Query) ([]authz.Tuple, error) { return nil, nil }

// TestAnAgentsDelegatesAreGrantedAndWithdrawn needs AGENTAREA_DB_TEST_URL.
func TestAnAgentsDelegatesAreGrantedAndWithdrawn(t *testing.T) {
	ctx := context.Background()
	d := clientOpenDB(t)
	g := newTupleGraph()
	s := New(Deps{DB: d, Graph: g})
	ws, _ := scope.NewWorkspace(uuid.NewString(), "acme")
	owner := authn.Caller{Principal: authn.Principal{UserID: "owner"}, Workspace: ws}
	editor := authn.Caller{Principal: authn.Principal{UserID: "editor"}, Workspace: ws}
	helper, err := s.Create(ctx, owner, Create{Name: "Helper", AgentType: "standard"})
	if err != nil {
		t.Fatal(err)
	}
	b := helper.Agent.ID
	withHelper := []domain.Tool{delegateTo(b)}

	var refused *PermissionError
	if _, err := s.Create(ctx, editor, Create{Name: "Lead", AgentType: "standard", Tools: withHelper}); !errors.As(err, &refused) {
		t.Fatalf("a delegate the editor may not run: %v", err)
	}
	if got := createAgents(t, s, d, editor); len(got) != 1 {
		t.Fatalf("a refused create stored %d agents", len(got))
	}
	g.tuples[authz.Tuple{User: authz.UserSubject("editor"), Relation: authz.RelInvoker, Object: authz.ObjectRef(authz.TypeResource, b)}] = true
	lead, err := s.Create(ctx, editor, Create{Name: "Lead", AgentType: "standard", Tools: withHelper})
	if err != nil {
		t.Fatal(err)
	}
	a := lead.Agent.ID
	if !g.has(authz.DelegateGrant(a, b)) {
		t.Fatal("a configured delegate was not granted")
	}
	none := []domain.Tool{}
	if _, err := s.Update(ctx, editor, a, Patch{Tools: &none}); err != nil {
		t.Fatal(err)
	}
	if g.has(authz.DelegateGrant(a, b)) {
		t.Fatal("a removed delegate kept its grant")
	}
	if _, err := s.Update(ctx, editor, a, Patch{Tools: &withHelper}); err != nil || !g.has(authz.DelegateGrant(a, b)) {
		t.Fatalf("a delegate configured again: %v", err)
	}
	stored, _, err := s.load(ctx, ws, uuid.MustParse(a), false)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.unmake(ctx, editor, a, toolsFromColumn(stored.Tools)); err != nil {
		t.Fatal(err)
	}
	if g.has(authz.DelegateGrant(a, b)) {
		t.Fatal("a deleted agent kept its delegate's grant")
	}
}
