package store

import (
	"context"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/domain"
)

// Pins are what userID keeps in their sidebar of the session's workspace, in their order.
func (Store) Pins(ctx context.Context, s db.Session, userID string) ([]domain.Pin, error) {
	rows, err := New(s.Q()).ListPins(ctx, ListPinsParams{WorkspaceID: s.Workspace().ID(), UserID: userID})
	if err != nil {
		return nil, err
	}
	out := make([]domain.Pin, len(rows))
	for i, r := range rows {
		out[i] = domain.Pin{Kind: r.Kind, Ref: r.Ref}
	}
	return out, nil
}

// ReplacePins makes pins, in this order, all userID keeps in the session's workspace.
func (Store) ReplacePins(ctx context.Context, s db.Session, userID string, pins []domain.Pin, now time.Time) error {
	q := New(s.Q())
	if err := q.DeletePins(ctx, DeletePinsParams{WorkspaceID: s.Workspace().ID(), UserID: userID}); err != nil {
		return err
	}
	for i, p := range pins {
		if err := q.InsertPin(ctx, InsertPinParams{
			WorkspaceID: s.Workspace().ID(), UserID: userID, Kind: p.Kind, Ref: p.Ref, Position: int32(i), Now: naive(now),
		}); err != nil {
			return err
		}
	}
	return nil
}
