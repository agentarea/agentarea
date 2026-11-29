package service

import (
	"context"
	"testing"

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
	m := Memberships{DB: fakeDB{}, Store: st}
	for user, want := range map[string]bool{"u-owner": true, "u-member": true, "u-gone": false} {
		if got, err := m.Belongs(context.Background(), "w1", user); err != nil || got != want {
			t.Errorf("%s: %v %v, want %v", user, got, err, want)
		}
	}
	if got, err := m.Belongs(context.Background(), "u-personal", "u-personal"); err != nil || !got {
		t.Errorf("a personal workspace's user: %v %v", got, err)
	}
}
