package store

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
)

// Accounts is the connection_accounts repository.
type Accounts struct{}

// AccountNew is the row Insert writes.
type AccountNew struct {
	ID, ConnectionID, AuthConfigID uuid.UUID
	EndUserID                      string
	Status                         string
	Now                            time.Time
}

func accountFrom(r ListConnectionAccountsRow) domain.Account {
	return domain.Account{
		ID: r.ID.String(), ConnectionID: r.ConnectionID.String(), EndUserID: r.EndUserID, AuthConfigID: r.AuthConfigID.String(),
		Label: fromText(r.Label), Status: r.Status, CreatedAt: fromTimestamp(r.CreatedAt), UpdatedAt: fromTimestamp(r.UpdatedAt),
	}
}

// Insert writes an account in the session's workspace.
func (Accounts) Insert(ctx context.Context, s db.Session, n AccountNew) error {
	return New(s.Q()).InsertConnectionAccount(ctx, InsertConnectionAccountParams{
		ID: n.ID, WorkspaceID: s.Workspace().ID(), ConnectionID: n.ConnectionID, EndUserID: n.EndUserID,
		AuthConfigID: n.AuthConfigID, Label: pgtype.Text{}, Status: n.Status, Now: naive(n.Now),
	})
}

// List is a connection's accounts, newest first: everyone's when endUser is
// nil, else that person's and those of named, whoever they belong to.
func (Accounts) List(ctx context.Context, s db.Session, connection uuid.UUID, endUser *string, named []uuid.UUID) ([]domain.Account, error) {
	if named == nil {
		named = []uuid.UUID{}
	}
	rows, err := New(s.Q()).ListConnectionAccounts(ctx, ListConnectionAccountsParams{
		WorkspaceID: s.Workspace().ID(), ConnectionID: connection, EndUserID: text(endUser), Named: named})
	if err != nil {
		return nil, err
	}
	out := make([]domain.Account, 0, len(rows))
	for _, r := range rows {
		out = append(out, accountFrom(r))
	}
	return out, nil
}

// Lock reads one account of a connection FOR UPDATE; s must be a transaction.
func (Accounts) Lock(ctx context.Context, s db.Session, connection, id uuid.UUID) (domain.Account, bool, error) {
	r, err := New(s.Q()).LockConnectionAccount(ctx, LockConnectionAccountParams{ID: id, WorkspaceID: s.Workspace().ID(), ConnectionID: connection})
	if IsNoRows(err) {
		return domain.Account{}, false, nil
	}
	if err != nil {
		return domain.Account{}, false, err
	}
	return accountFrom(ListConnectionAccountsRow(r)), true, nil
}

// SetStatus changes an account's status; false when the workspace has none by id.
func (Accounts) SetStatus(ctx context.Context, s db.Session, id uuid.UUID, status string, now time.Time) (bool, error) {
	n, err := New(s.Q()).SetConnectionAccountStatus(ctx, SetConnectionAccountStatusParams{
		ID: id, WorkspaceID: s.Workspace().ID(), Status: status, Now: naive(now)})
	return n > 0, err
}

// SetLabel names an account as the provider does.
func (Accounts) SetLabel(ctx context.Context, s db.Session, id uuid.UUID, label string, now time.Time) error {
	_, err := New(s.Q()).SetConnectionAccountLabel(ctx, SetConnectionAccountLabelParams{
		ID: id, WorkspaceID: s.Workspace().ID(), Label: text(&label), Now: naive(now)})
	return err
}

// SetMode says whose accounts an API connection of the workspace works
// through; false when it has no such connection.
func (Accounts) SetMode(ctx context.Context, s db.Session, connection uuid.UUID, mode string, now time.Time) (bool, error) {
	n, err := New(s.Q()).SetConnectionAccountsMode(ctx, SetConnectionAccountsModeParams{
		ID: connection, WorkspaceID: s.Workspace().ID(), Accounts: mode, Now: naive(now)})
	return n > 0, err
}
