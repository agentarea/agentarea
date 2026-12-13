package store

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
)

// NamedInstance is a connection carrying a name, as binding reads it.
type NamedInstance struct {
	ID        uuid.UUID
	CreatedBy string
	ManagedBy *string
}

// CreatedBy are the ids of the MCP server instances and OpenAPI connections userID added to the
// session's workspace at or before before.
func (Lookup) CreatedBy(ctx context.Context, s db.Session, userID string, before time.Time) ([]string, error) {
	ids, err := New(s.Q()).ConnectionsCreatedBy(ctx, ConnectionsCreatedByParams{WorkspaceID: s.Workspace().ID(), CreatedBy: userID,
		Before: pgtype.Timestamp{Time: before.UTC().Truncate(time.Microsecond), Valid: true}})
	if err != nil {
		return nil, err
	}
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id.String()
	}
	return out, nil
}

// ConnectionsNamed are the connections of kind ("" for either) visible to the
// session's workspace named name, newest first.
func (Lookup) ConnectionsNamed(ctx context.Context, s db.Session, name, kind string) ([]NamedInstance, error) {
	rows, err := New(s.Q()).ConnectionsNamed(ctx, ConnectionsNamedParams{Name: name, Kind: kind, WorkspaceID: s.Workspace().ID()})
	if err != nil {
		return nil, err
	}
	out := make([]NamedInstance, len(rows))
	for i, r := range rows {
		out[i] = NamedInstance{ID: r.ID, CreatedBy: r.CreatedBy, ManagedBy: fromText(r.ManagedBy)}
	}
	return out, nil
}
