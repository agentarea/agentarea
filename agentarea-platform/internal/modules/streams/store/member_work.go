package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/domain"
)

// MemberWork is the triggers and sources a member created in a session's workspace.
type MemberWork struct{}

// Counts is how many of the member's triggers are active and how many of their sources run.
func (MemberWork) Counts(ctx context.Context, s db.Session, userID string) (triggers, sources int64, err error) {
	q := New(s.Q())
	ws := s.Workspace().ID()
	if triggers, err = q.CountMemberTriggers(ctx, CountMemberTriggersParams{WorkspaceID: ws, CreatedBy: userID}); err != nil {
		return 0, 0, err
	}
	sources, err = q.CountMemberSources(ctx, CountMemberSourcesParams{WorkspaceID: ws, CreatedBy: userID})
	return triggers, sources, err
}

// Keep marks the member's triggers kept by by at at; a trigger kept before keeps its mark.
func (MemberWork) Keep(ctx context.Context, s db.Session, userID, by string, at time.Time) (int64, error) {
	return New(s.Q()).KeepMemberTriggers(ctx, KeepMemberTriggersParams{
		KeptBy: pgtype.Text{String: by, Valid: by != ""}, At: naive(at), WorkspaceID: s.Workspace().ID(), CreatedBy: userID,
	})
}

// Unkeep clears the kept mark of the member's triggers.
func (MemberWork) Unkeep(ctx context.Context, s db.Session, userID string) (int64, error) {
	return New(s.Q()).UnkeepMemberTriggers(ctx, UnkeepMemberTriggersParams{WorkspaceID: s.Workspace().ID(), CreatedBy: userID})
}

// ToPark is the member's triggers not yet stopped for a new owner.
func (MemberWork) ToPark(ctx context.Context, s db.Session, userID string) ([]domain.Trigger, error) {
	rows, err := New(s.Q()).MemberTriggersToPark(ctx, MemberTriggersToParkParams{WorkspaceID: s.Workspace().ID(), CreatedBy: userID})
	if err != nil {
		return nil, err
	}
	out := make([]domain.Trigger, 0, len(rows))
	for _, r := range rows {
		t, err := toTrigger(r)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

// StopSources stops the member's running sources at at.
func (MemberWork) StopSources(ctx context.Context, s db.Session, userID string, at time.Time) (int64, error) {
	return New(s.Q()).StopMemberSources(ctx, StopMemberSourcesParams{At: tz(at), WorkspaceID: s.Workspace().ID(), CreatedBy: userID})
}
