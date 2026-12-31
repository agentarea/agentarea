package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	agentsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

// invokeGraph answers can_invoke from its grants, keyed "<subject> <resource id>".
type invokeGraph struct {
	grants map[string]bool
	err    error
	asked  []string
}

func (g *invokeGraph) Check(_ context.Context, subject, relation, objectType, id string) (bool, error) {
	g.asked = append(g.asked, subject+" "+relation+" "+objectType+":"+id)
	if g.err != nil {
		return false, g.err
	}
	return relation == authz.CanInvoke && objectType == authz.TypeResource && g.grants[subject+" "+id], nil
}

func (g *invokeGraph) BatchCheck(context.Context, []authz.CheckItem) ([]bool, error) {
	return nil, errors.New("delegation asks one question at a time")
}

var errReachedDB = errors.New("reached the database")

// reachedDB stops a delegation at its first read or write: it got past every check.
type reachedDB struct{ db.Database }

func (reachedDB) Read(context.Context, scope.Workspace) (db.Session, func(), error) {
	return db.Session{}, func() {}, errReachedDB
}

func (reachedDB) Write(context.Context, scope.Workspace, func(context.Context, db.Session) error) error {
	return errReachedDB
}

func delegationWorld(g *invokeGraph) (*Service, Principal, string) {
	p := Principal{WorkspaceID: uuid.NewString(), UserID: "user-1", AgentID: uuid.NewString()}
	child := uuid.NewString()
	s := New(Deps{DB: reachedDB{}, Pricing: eurPricing{}, Policies: fakePolicies{}, Log: quiet(), Audit: &fakeAudit{},
		Agents: fakeAgents{child: agentsapi.Definition{Name: "helper", ModelID: "m1"}}, Graph: g})
	return s, p, child
}

func TestADelegationTheGraphDoesNotGrantIsRefused(t *testing.T) {
	g := &invokeGraph{grants: map[string]bool{}}
	s, p, child := delegationWorld(g)
	out, err := s.CreateDelegationTask(context.Background(), p, DelegationInput{ParentTaskID: uuid.NewString(), TargetAgentID: child,
		TargetAgentName: "helper", RunBudget: dec("1")})
	if err != nil || out.Status != "failed" || !strings.Contains(out.Error, authz.ErrDenied.Error()) {
		t.Fatalf("an ungranted delegation: %+v %v", out, err)
	}
	want := authz.AgentSubject(p.AgentID) + " " + authz.CanInvoke + " " + authz.ObjectRef(authz.TypeResource, child)
	if len(g.asked) != 1 || g.asked[0] != want {
		t.Fatalf("asked %v, want %s", g.asked, want)
	}
	cont, err := s.ContinueDelegationTask(context.Background(), p, ContinueInput{ParentTaskID: uuid.NewString(), ChildTaskID: uuid.NewString(),
		TargetAgentID: child, TargetAgentName: "helper", RunBudget: dec("1")})
	if err != nil || cont.Status != "failed" || !strings.Contains(cont.Error, authz.ErrDenied.Error()) {
		t.Fatalf("an ungranted continuation: %+v %v", cont, err)
	}
}

func TestADelegationTheGraphGrantsGoesOn(t *testing.T) {
	g := &invokeGraph{grants: map[string]bool{}}
	s, p, child := delegationWorld(g)
	g.grants[authz.AgentSubject(p.AgentID)+" "+child] = true
	if _, err := s.CreateDelegationTask(context.Background(), p, DelegationInput{ParentTaskID: uuid.NewString(), TargetAgentID: child,
		TargetAgentName: "helper", RunBudget: dec("1")}); !errors.Is(err, errReachedDB) {
		t.Fatalf("a granted delegation stopped before storing its task: %v", err)
	}
	if _, err := s.ContinueDelegationTask(context.Background(), p, ContinueInput{ParentTaskID: uuid.NewString(), ChildTaskID: uuid.NewString(),
		TargetAgentID: child, TargetAgentName: "helper", RunBudget: dec("1")}); !errors.Is(err, errReachedDB) {
		t.Fatalf("a granted continuation stopped before reading its task: %v", err)
	}
}

func TestAnAcceptanceCheckRunsOnItsStartersGrantNotTheExecutors(t *testing.T) {
	g := &invokeGraph{grants: map[string]bool{}}
	s, p, checker := delegationWorld(g)
	in := DelegationInput{ParentTaskID: uuid.NewString(), TargetAgentID: checker, TargetAgentName: "checker", RunBudget: dec("1"), Acceptance: true}
	out, err := s.CreateDelegationTask(context.Background(), p, in)
	if err != nil || out.Status != "failed" || !strings.Contains(out.Error, authz.ErrDenied.Error()) {
		t.Fatalf("a check its starter may not run: %+v %v", out, err)
	}
	want := authz.UserSubject(p.UserID) + " " + authz.CanInvoke + " " + authz.ObjectRef(authz.TypeResource, checker)
	if len(g.asked) != 1 || g.asked[0] != want {
		t.Fatalf("asked %v, want %s", g.asked, want)
	}
	g.grants[authz.UserSubject(p.UserID)+" "+checker] = true
	if _, err := s.CreateDelegationTask(context.Background(), p, in); !errors.Is(err, errReachedDB) {
		t.Fatalf("a check its starter may run stopped before storing its task: %v", err)
	}
}

func TestAStepRunsOnItsStartersGrantNotTheTasksAgents(t *testing.T) {
	g := &invokeGraph{grants: map[string]bool{}}
	s, p, child := delegationWorld(g)
	in := DelegationInput{ParentTaskID: uuid.NewString(), TargetAgentID: child, TargetAgentName: "helper", RunBudget: dec("1"), Step: &api.TaskStep{Key: "a"}}
	g.grants[authz.AgentSubject(p.AgentID)+" "+child] = true
	out, err := s.CreateDelegationTask(context.Background(), p, in)
	if err != nil || out.Status != "failed" || !strings.Contains(out.Error, authz.ErrDenied.Error()) {
		t.Fatalf("a step its starter may not run: %+v %v", out, err)
	}
	g.grants[authz.UserSubject(p.UserID)+" "+child] = true
	if _, err := s.CreateDelegationTask(context.Background(), p, in); !errors.Is(err, errReachedDB) {
		t.Fatalf("a step its starter may run stopped before storing its task: %v", err)
	}
}

func TestAStepThatNamesItsModelNeedsNoneOnItsAgent(t *testing.T) {
	g := &invokeGraph{grants: map[string]bool{}}
	s, p, child := delegationWorld(g)
	s.d.Agents = fakeAgents{child: agentsapi.Definition{Name: "helper"}}
	g.grants[authz.UserSubject(p.UserID)+" "+child] = true
	in := DelegationInput{ParentTaskID: uuid.NewString(), TargetAgentID: child, TargetAgentName: "helper", RunBudget: dec("1"), Step: &api.TaskStep{Key: "a"}}
	if out, err := s.CreateDelegationTask(context.Background(), p, in); err != nil || !strings.Contains(out.Error, "no model configured") {
		t.Fatalf("no model anywhere: %+v %v", out, err)
	}
	in.Step.Parameters = map[string]any{api.ParamModelOverride: uuid.NewString()}
	if out, err := s.CreateDelegationTask(context.Background(), p, in); !errors.Is(err, errReachedDB) {
		t.Fatalf("a step with its own model: %+v %v", out, err)
	}
}

func TestACheckerOnAClientIsRefused(t *testing.T) {
	g := &invokeGraph{grants: map[string]bool{}}
	s, p, checker := delegationWorld(g)
	s.d.Agents = fakeAgents{checker: agentsapi.Definition{Name: "checker", ClientID: "client-1"}}
	g.grants[authz.UserSubject(p.UserID)+" "+checker] = true
	out, err := s.CreateDelegationTask(context.Background(), p, DelegationInput{ParentTaskID: uuid.NewString(), TargetAgentID: checker,
		TargetAgentName: "checker", RunBudget: dec("1"), Acceptance: true})
	if err != nil || out.Status != "failed" || !strings.Contains(out.Error, "runs on a client") {
		t.Fatalf("a checker that would work in the task's own files: %+v %v", out, err)
	}
}

func TestADelegationTheGraphCannotAnswerIsAnError(t *testing.T) {
	boom := errors.New("graph unreachable")
	s, p, child := delegationWorld(&invokeGraph{err: boom})
	out, err := s.CreateDelegationTask(context.Background(), p, DelegationInput{ParentTaskID: uuid.NewString(), TargetAgentID: child,
		TargetAgentName: "helper", RunBudget: dec("1")})
	if !errors.Is(err, boom) || out.Status != "" {
		t.Fatalf("an unanswered check: %+v %v", out, err)
	}
	s.d.Graph = nil
	if _, err := s.CreateDelegationTask(context.Background(), p, DelegationInput{ParentTaskID: uuid.NewString(), TargetAgentID: child,
		TargetAgentName: "helper", RunBudget: dec("1")}); err == nil || errors.Is(err, errReachedDB) {
		t.Fatalf("a delegation without the graph: %v", err)
	}
}

// everyInvoke lets every agent invoke every agent.
type everyInvoke struct{}

func (everyInvoke) Check(context.Context, string, string, string, string) (bool, error) {
	return true, nil
}

func (everyInvoke) BatchCheck(_ context.Context, items []authz.CheckItem) ([]bool, error) {
	out := make([]bool, len(items))
	for i := range out {
		out[i] = true
	}
	return out, nil
}

func TestASavedTaskCalledAsAToolRunsOnTheAgentsGrant(t *testing.T) {
	g := &invokeGraph{grants: map[string]bool{}}
	s, p, child := delegationWorld(g)
	in := DelegationInput{ParentTaskID: uuid.NewString(), TargetAgentID: child, TargetAgentName: "helper", RunBudget: dec("1"),
		Step: &api.TaskStep{DefinitionID: uuid.NewString()}, SavedTask: true}
	g.grants[authz.UserSubject(p.UserID)+" "+child] = true
	if out, err := s.CreateDelegationTask(context.Background(), p, in); err != nil || out.Status != "failed" || !strings.Contains(out.Error, authz.ErrDenied.Error()) {
		t.Fatalf("a saved task the agent was not given: %+v %v", out, err)
	}
	g.grants[authz.AgentSubject(p.AgentID)+" "+child] = true
	if _, err := s.CreateDelegationTask(context.Background(), p, in); !errors.Is(err, errReachedDB) {
		t.Fatalf("a saved task the agent has: %v", err)
	}
}
