package service

import (
	"context"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/domain"
)

func TestWorkspaceOwner(t *testing.T) {
	st := &fakeStore{workspaces: map[string]domain.Workspace{"w1": {ID: "w1", OwnerUserID: "u-owner"}}}
	o := WorkspaceOwners{DB: fakeDB{}, Store: st}
	if id, ok, err := o.Owner(context.Background(), "w1"); err != nil || !ok || id != "u-owner" {
		t.Fatalf("owner: %q %v %v", id, ok, err)
	}
	if id, ok, err := o.Owner(context.Background(), "gone"); err != nil || ok || id != "" {
		t.Fatalf("missing workspace: %q %v %v", id, ok, err)
	}
}

func TestBelongingIsTheOwnerOrAMembershipRow(t *testing.T) {
	st := &fakeStore{workspaces: map[string]domain.Workspace{"w1": {ID: "w1", OwnerUserID: "u-owner"}}, members: map[string]bool{"w1/u-member": true}}
	m := Memberships{Store: st}
	for user, want := range map[string]bool{"u-owner": true, "u-member": true, "u-gone": false} {
		if got, err := m.Belongs(context.Background(), nil, "w1", user); err != nil || got != want {
			t.Errorf("%s: %v %v, want %v", user, got, err, want)
		}
	}
	if got, err := m.Belongs(context.Background(), nil, "u-personal", "u-personal"); err != nil || !got {
		t.Errorf("a personal workspace's user: %v %v", got, err)
	}
}

// A removal stands while the member is gone and it is their latest one; one recorded before
// the removals table existed stands while they are gone.
func TestARemovalStandsOnlyWhileTheMemberIsGoneAndItIsTheirLatest(t *testing.T) {
	st := &fakeStore{workspaces: map[string]domain.Workspace{"w1": {ID: "w1", OwnerUserID: "u-owner"}}, members: map[string]bool{},
		removals: map[string]string{"w1/u-gone": "e2"}}
	m := Memberships{Store: st}
	ws, err := scope.NewWorkspace("w1", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		user, event string
		back, want  bool
	}{
		{"u-gone", "e2", false, true},
		{"u-gone", "e1", false, false},
		{"u-gone", "e2", true, false},
		{"u-legacy", "e0", false, true},
	} {
		st.members["w1/"+c.user] = c.back
		got, err := m.Ended(context.Background(), db.NewTxSession(ws, nil), api.MembershipEnded{EventID: c.event, WorkspaceID: "w1", UserID: c.user})
		if err != nil || got != c.want {
			t.Errorf("%+v: %v %v", c, got, err)
		}
	}
	if _, err := m.Ended(context.Background(), db.NewTxSession(ws, nil), api.MembershipEnded{EventID: "e2", WorkspaceID: "w2", UserID: "u-gone"}); err == nil {
		t.Error("a removal from another workspace was read in w1")
	}
}
