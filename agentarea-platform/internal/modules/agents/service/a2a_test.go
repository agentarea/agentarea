package service

import (
	"context"
	"errors"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/domain"
)

// a2aGraph grants the relations it lists, keyed "<subject> <relation>", on any agent.
type a2aGraph struct {
	Graph
	grants map[string]bool
	err    error
}

func (g a2aGraph) Check(_ context.Context, subject, relation, _, _ string) (bool, error) {
	return g.grants[subject+" "+relation], g.err
}

func TestA2AAllowedAsksTheGraph(t *testing.T) {
	ctx := context.Background()
	agent := domain.Agent{ID: "a1", WorkspaceID: "w1"}
	g := a2aGraph{grants: map[string]bool{
		"User:reader can_read": true,
		"User:runner can_read": true, "User:runner can_invoke": true,
		"User:issuer can_read": true, "User:issuer can_invoke": true,
	}}
	member := func(user string) *authn.Principal {
		return &authn.Principal{UserID: user, AccessibleWorkspaces: []string{"w1"}}
	}
	for name, c := range map[string]struct {
		p          *authn.Principal
		permission string
		want       bool
	}{
		"anonymous":                      {nil, A2APermRead, false},
		"member the graph gives nothing": {member("nobody"), A2APermRead, false},
		"member who reads":               {member("reader"), A2APermRead, true},
		"member who reads, rpc":          {member("reader"), A2APermExecute, false},
		"member who runs, rpc":           {member("runner"), A2APermExecute, true},
		"credential of another ws":       {&authn.Principal{UserID: "runner", AccessibleWorkspaces: []string{"w2"}}, A2APermExecute, false},
		"own key, issuer may run":        {&authn.Principal{UserID: "issuer", BoundAgentID: "a1", BoundWorkspaceID: "w1"}, A2APermExecute, true},
		"own key, issuer may not run":    {&authn.Principal{UserID: "reader", BoundAgentID: "a1", BoundWorkspaceID: "w1"}, A2APermExecute, false},
		"key of another agent":           {&authn.Principal{UserID: "issuer", BoundAgentID: "a2", BoundWorkspaceID: "w1", AccessibleWorkspaces: []string{"w1"}}, A2APermRead, false},
		"key of another ws":              {&authn.Principal{UserID: "issuer", BoundAgentID: "a1", BoundWorkspaceID: "w2"}, A2APermRead, false},
	} {
		got, err := a2aAllowed(ctx, g, c.p, agent, c.permission)
		if err != nil || got != c.want {
			t.Errorf("%s: %v %v", name, got, err)
		}
	}
	boom := errors.New("graph unreachable")
	if _, err := a2aAllowed(ctx, a2aGraph{err: boom}, member("runner"), agent, A2APermRead); !errors.Is(err, boom) {
		t.Errorf("an unanswered check: %v", err)
	}
	var unwired *UnwiredError
	if _, err := a2aAllowed(ctx, nil, member("runner"), agent, A2APermRead); !errors.As(err, &unwired) {
		t.Errorf("no graph: %v", err)
	}
}

func TestA2ARequireExecuteRefusesAReader(t *testing.T) {
	ctx := context.Background()
	g := a2aGraph{grants: map[string]bool{"User:reader can_read": true, "User:runner can_read": true, "User:runner can_invoke": true}}
	a := NewA2A(&Service{d: Deps{Graph: g}}, A2APorts{})
	adm := A2AAdmission{Agent: domain.Agent{ID: "a1", WorkspaceID: "w1"},
		Principal: &authn.Principal{UserID: "reader", AccessibleWorkspaces: []string{"w1"}}, Auth: domain.A2AAuth{Permissions: []string{A2APermRead}}}
	var forbidden *A2AForbiddenError
	if err := a.Require(ctx, &adm, A2APermExecute); !errors.As(err, &forbidden) || forbidden.Permission != A2APermExecute {
		t.Fatalf("a reader calling the agent: %v", err)
	}
	adm.Principal.UserID = "runner"
	if err := a.Require(ctx, &adm, A2APermExecute); err != nil || adm.Auth.Permissions[0] != A2APermExecute {
		t.Fatalf("a member who may run it: %v %v", err, adm.Auth.Permissions)
	}
	adm.Principal = nil
	if err := a.Require(ctx, &adm, A2APermExecute); !errors.Is(err, ErrA2AAuthRequired) {
		t.Fatalf("anonymous: %v", err)
	}
}

func TestA2ACallerOfAnAgentKey(t *testing.T) {
	adm := A2AAdmission{
		Principal: &authn.Principal{UserID: "u", BoundAgentID: "a1", BoundWorkspaceID: "w1"},
		Auth:      domain.A2AAuth{Authenticated: true, UserID: "u", WorkspaceID: "w1", AgentKeyID: "k1"},
	}
	c, err := a2aCaller(adm)
	if err != nil {
		t.Fatal(err)
	}
	if c.Workspace.ID() != "w1" || c.AdminWorkspaces == nil || len(c.AdminWorkspaces) != 0 || c.Credential.KeyID != "k1" || c.Credential.Kind != authn.KindAPIKey {
		t.Errorf("%+v", c)
	}
	var rpc *domain.A2ARPCError
	if _, err := a2aCaller(A2AAdmission{}); !errors.As(err, &rpc) || rpc.Message != "A2A requests require an authenticated user" {
		t.Errorf("anonymous: %v", err)
	}
}

type a2aFakeTasks struct{ got A2ACall }

func (f *a2aFakeTasks) Handle(_ context.Context, call A2ACall) (domain.A2AJSON, error) {
	f.got = call
	if call.Method == "CancelTask" {
		return nil, &domain.A2ARPCError{Code: domain.A2ACodeTaskNotFound, Message: "Task not found"}
	}
	return domain.A2AJSON{{Key: "id", Value: "t1"}}, nil
}

func TestA2ADispatchRoutesTaskMethods(t *testing.T) {
	ctx := context.Background()
	member := &authn.Principal{UserID: "u", AccessibleWorkspaces: []string{"w1"}}
	adm := A2AAdmission{
		Agent: domain.Agent{ID: "7d1c1b9e-3c2a-4f7e-9a51-0e7d2f3b4c5d", WorkspaceID: "w1"}, Principal: member,
		Auth: domain.A2AAuth{Authenticated: true, UserID: "u", WorkspaceID: "w1"},
	}
	unwired := NewA2A(&Service{}, A2APorts{})
	got, _ := unwired.Dispatch(ctx, adm, "rpc", domain.A2ARPCRequest{ID: "1", Method: "GetTask"}, "1.0")
	if e, _ := got.Get("error"); e == nil {
		t.Fatalf("unwired GetTask answered %v", got)
	}
	tasks := &a2aFakeTasks{}
	wired := NewA2A(&Service{}, A2APorts{Tasks: tasks})
	got, _ = wired.Dispatch(ctx, adm, "rpc", domain.A2ARPCRequest{ID: "1", Method: "GetTask", Params: domain.A2AJSON{{Key: "id", Value: "t1"}}, HasParams: true}, "1.0")
	if r, _ := got.Get("result"); r == nil || tasks.got.Method != "GetTask" || tasks.got.Caller.Workspace.ID() != "w1" || tasks.got.RPCURL != "rpc" {
		t.Errorf("%v %+v", got, tasks.got)
	}
	got, _ = wired.Dispatch(ctx, adm, "rpc", domain.A2ARPCRequest{ID: "2", Method: "CancelTask"}, "1.0")
	if e, _ := got.Get("error"); e == nil {
		t.Errorf("%v", got)
	}
	got, _ = wired.Dispatch(ctx, adm, "rpc", domain.A2ARPCRequest{ID: "3", Method: "SendStreamingMessage"}, "1.0")
	if e, _ := got.Get("error"); e.(domain.A2AJSON)[1].Value != "SendStreamingMessage is not available yet" {
		t.Errorf("%v", got)
	}
}

func TestA2APortsUnwired(t *testing.T) {
	a := NewA2A(&Service{}, A2APorts{})
	var unwired *UnwiredError
	if _, err := a.ReadCard(context.Background(), "http://peer"); !errors.As(err, &unwired) {
		t.Errorf("card: %v", err)
	}
	if _, err := a.Principal(context.Background(), "tok"); !errors.As(err, &unwired) {
		t.Errorf("principal: %v", err)
	}
	if p, err := a.Principal(context.Background(), ""); p != nil || err != nil {
		t.Errorf("no token: %v %v", p, err)
	}
	if err := a.Limit(context.Background(), "ip:1"); err != nil {
		t.Errorf("limit: %v", err)
	}
}

func (f *a2aFakeTasks) Stream(context.Context, A2ACall, func(domain.A2AJSON) error) error {
	return domain.A2AUnavailable("stream")
}

func TestA2ACallerOfAPersonalKeyIsNoAgentKey(t *testing.T) {
	adm := A2AAdmission{
		Principal: &authn.Principal{UserID: "u", BoundWorkspaceID: "w1", AccessibleWorkspaces: []string{"w1"},
			Credential: &authn.Credential{Kind: authn.KindAPIKey, KeyID: "personal"}},
		Auth: domain.A2AAuth{Authenticated: true, UserID: "u", WorkspaceID: "w1"},
	}
	c, err := a2aCaller(adm)
	if err != nil {
		t.Fatal(err)
	}
	if c.Credential != nil {
		t.Errorf("a personal key passes as an agent key: %+v", c.Credential)
	}
}
