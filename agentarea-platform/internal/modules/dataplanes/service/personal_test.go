package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/domain"
)

func personalFixture(t *testing.T) (*fixture, domain.Joined) {
	t.Helper()
	f := newFixture()
	f.graph.members["member-1"], f.graph.members["member-2"] = ws1, ws1
	return f, f.joinPersonal(t, "member-1")
}

func (f *fixture) joinPersonal(t *testing.T, user string) domain.Joined {
	t.Helper()
	_, secret, err := f.svc.CreateJoinToken(context.Background(), caller(t, user, ws1), domain.NewJoinToken{Name: "laptop", Personal: true})
	if err != nil {
		t.Fatal(err)
	}
	j, err := f.svc.Join(context.Background(), domain.JoinRequest{Token: secret, Name: "laptop"})
	if err != nil {
		t.Fatal(err)
	}
	return j
}

func (f *fixture) may(t *testing.T, user, relation, machine string) bool {
	t.Helper()
	ok, err := f.graph.Check(context.Background(), authz.UserSubject(user), relation, authz.TypeDataplane, machine)
	if err != nil {
		t.Fatal(err)
	}
	return ok
}

func TestAMemberJoinsAMachineOnlyTheyRunWorkOn(t *testing.T) {
	f, j := personalFixture(t)
	if domain.IsSecret(j.Key, domain.KeyKind) || !domain.IsKey(j.Key) {
		t.Fatal("a release without personal machines would take this key for the workspace's")
	}
	for user, want := range map[string][2]bool{"member-1": {true, true}, admin: {true, false}, "member-2": {false, false}} {
		if got := [2]bool{f.may(t, user, authz.CanManage, j.ID), f.may(t, user, authz.CanRun, j.ID)}; got != want {
			t.Errorf("%s manages, runs: %v, want %v", user, got, want)
		}
	}
	mine, err := f.svc.ListDataplanes(context.Background(), caller(t, "member-1", ws1))
	if err != nil || len(mine) != 1 || mine[0].OwnerID != "member-1" {
		t.Fatalf("the owner lists %+v, %v", mine, err)
	}
	others, err := f.svc.ListDataplanes(context.Background(), caller(t, "member-2", ws1))
	if err != nil || len(others) != 0 {
		t.Fatalf("another member lists %+v, %v", others, err)
	}
}

func TestAPersonalJoinTokenAdmitsOneMachineForMinutes(t *testing.T) {
	f := newFixture()
	f.graph.members["member-1"] = ws1
	ctx, c, later := context.Background(), caller(t, "member-1", ws1), f.now.Add(24*time.Hour)
	tok, secret, err := f.svc.CreateJoinToken(ctx, c, domain.NewJoinToken{Name: "laptop", Personal: true, ExpiresAt: &later})
	if err != nil {
		t.Fatal(err)
	}
	if tok.MaxUses == nil || *tok.MaxUses != 1 || tok.ExpiresAt == nil || tok.ExpiresAt.After(f.now.Add(domain.PersonalJoinWithin)) {
		t.Fatalf("token %+v", tok)
	}
	// A release without personal machines must not take it for the workspace's.
	if domain.IsSecret(secret, domain.JoinTokenKind) {
		t.Fatal("a personal token looks like a workspace's")
	}
	two := 2
	var invalid *domain.InvalidError
	if _, _, err := f.svc.CreateJoinToken(ctx, c, domain.NewJoinToken{Name: "laptop", Personal: true, MaxUses: &two}); !errors.As(err, &invalid) {
		t.Fatalf("a personal token for two machines: %v", err)
	}
}

func TestOnlyAPersonOfTheWorkspaceJoinsAPersonalMachine(t *testing.T) {
	f := newFixture()
	f.graph.members["member-1"] = ws1
	turn := caller(t, "member-1", ws1)
	turn.Credential = &authn.Credential{Kind: authn.KindTurn}
	for name, c := range map[string]authn.Caller{"a stranger": caller(t, "stranger", ws1), "the model in a turn": turn} {
		if _, _, err := f.svc.CreateJoinToken(context.Background(), c, domain.NewJoinToken{Name: "laptop", Personal: true}); !errors.Is(err, authz.ErrDenied) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestAMachineSaysWhoseItIsAsItJoined(t *testing.T) {
	f, j := personalFixture(t)
	shared := f.join(t, "box")
	harness := []string{api.RoleHarness}
	for name, tc := range map[string]struct {
		key   string
		hello domain.Hello
		ok    bool
	}{
		"personal":                         {j.Key, domain.Hello{Personal: true, Roles: harness, Harnesses: []string{"claude"}}, true},
		"personal, silent about it":        {j.Key, domain.Hello{Roles: harness, Harnesses: []string{"claude"}}, false},
		"personal, hosting MCP":            {j.Key, domain.Hello{Personal: true}, false},
		"the workspace's":                  {shared.Key, domain.Hello{Roles: harness, Harnesses: []string{"codex"}}, true},
		"the workspace's, claimed as mine": {shared.Key, domain.Hello{Personal: true, Roles: harness, Harnesses: []string{"claude"}}, false},
	} {
		d, err := f.svc.Authenticate(context.Background(), tc.key)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.svc.Hello(context.Background(), d, tc.hello); (err == nil) != tc.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestPersonalMachinesHaveACapOfTheirOwn(t *testing.T) {
	f, _ := personalFixture(t)
	for range domain.MaxPersonalMachines - 1 {
		f.joinPersonal(t, "member-1")
	}
	_, secret, err := f.svc.CreateJoinToken(context.Background(), caller(t, "member-1", ws1), domain.NewJoinToken{Name: "one more", Personal: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Join(context.Background(), domain.JoinRequest{Token: secret, Name: "one more"}); !errors.Is(err, domain.ErrMachineLimit) {
		t.Fatalf("over the cap: %v", err)
	}
	f.joinPersonal(t, "member-2")
	for range maxMachines {
		f.join(t, "box")
	}
}

func TestRevokingAPersonalMachineLeavesNothingInTheGraph(t *testing.T) {
	f, j := personalFixture(t)
	if err := f.svc.RevokeDataplane(context.Background(), caller(t, admin, ws1), j.ID); err != nil {
		t.Fatal(err)
	}
	for tuple := range f.graph.tuples {
		if tuple.Object == authz.ObjectRef(authz.TypeDataplane, j.ID) {
			t.Errorf("left %+v", tuple)
		}
	}
}
