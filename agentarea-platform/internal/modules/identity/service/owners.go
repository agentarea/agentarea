package service

import (
	"context"
	"fmt"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/api"
)

// WorkspaceOwners implements api.WorkspaceOwners over the read pool.
type WorkspaceOwners struct {
	DB    db.Database
	Store WorkspaceRows
}

var _ api.WorkspaceOwners = WorkspaceOwners{}

// Owner implements api.WorkspaceOwners.
func (w WorkspaceOwners) Owner(ctx context.Context, workspaceID string) (string, bool, error) {
	q, release, err := w.DB.Global().Read(ctx)
	if err != nil {
		return "", false, err
	}
	defer release()
	ws, ok, err := w.Store.GetWorkspace(ctx, q, workspaceID)
	if err != nil || !ok {
		return "", false, err
	}
	return ws.OwnerUserID, true, nil
}

// MembershipRows is what Memberships reads.
type MembershipRows interface {
	WorkspaceRows
	MembershipExists(ctx context.Context, q db.Querier, workspaceID, userID string) (bool, error)
	LatestRemoval(ctx context.Context, s db.Session, userID string) (string, error)
}

// Memberships implements api.Memberships on the querier it is given.
type Memberships struct {
	Store MembershipRows
}

var _ api.Memberships = Memberships{}

// Belongs implements api.Memberships.
func (m Memberships) Belongs(ctx context.Context, q db.Querier, workspaceID, userID string) (bool, error) {
	return belongs(ctx, m.Store, q, workspaceID, userID)
}

// Ended implements api.Memberships. An event with no removal recorded (queued before removals
// were recorded) stands while the member is gone.
func (m Memberships) Ended(ctx context.Context, s db.Session, e api.MembershipEnded) (bool, error) {
	if e.WorkspaceID != s.Workspace().ID() {
		return false, fmt.Errorf("%s %s names workspace %s, read in %s", api.MembershipEndedEvent, e.EventID, e.WorkspaceID, s.Workspace().ID())
	}
	back, err := belongs(ctx, m.Store, s.Q(), e.WorkspaceID, e.UserID)
	if err != nil || back {
		return false, err
	}
	latest, err := m.Store.LatestRemoval(ctx, s, e.UserID)
	return latest == "" || latest == e.EventID, err
}

func belongs(ctx context.Context, st MembershipRows, q db.Querier, workspaceID, userID string) (bool, error) {
	row, err := st.MembershipExists(ctx, q, workspaceID, userID)
	if err != nil || row {
		return row, err
	}
	ws, ok, err := st.GetWorkspace(ctx, q, workspaceID)
	if err != nil {
		return false, err
	}
	owner := workspaceID
	if ok {
		owner = ws.OwnerUserID
	}
	return userID == owner, nil
}
