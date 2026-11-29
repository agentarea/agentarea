package service

import (
	"context"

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
}

// Memberships implements api.Memberships over the read pool.
type Memberships struct {
	DB    db.Database
	Store MembershipRows
}

var _ api.Memberships = Memberships{}

// Belongs implements api.Memberships.
func (m Memberships) Belongs(ctx context.Context, workspaceID, userID string) (bool, error) {
	q, release, err := m.DB.Global().Read(ctx)
	if err != nil {
		return false, err
	}
	defer release()
	return belongs(ctx, m.Store, q, workspaceID, userID)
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
