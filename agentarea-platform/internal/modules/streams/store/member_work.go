package store

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/domain"
)

// MemberWork is the triggers and sources a member created in a session's workspace. Each
// write touches only rows created at or before `before`: what the member made later, once
// back in the workspace, is not part of an earlier removal.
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

// Keep marks the member's triggers kept by by (none when empty) at at; a trigger kept
// before keeps its mark.
func (MemberWork) Keep(ctx context.Context, s db.Session, userID, by string, at, before time.Time) (int64, error) {
	return New(s.Q()).KeepMemberTriggers(ctx, KeepMemberTriggersParams{
		KeptBy: pgtype.Text{String: by, Valid: by != ""}, At: naive(at), WorkspaceID: s.Workspace().ID(), CreatedBy: userID,
		Before: naive(before),
	})
}

// Unkeep clears the kept mark of the member's triggers.
func (MemberWork) Unkeep(ctx context.Context, s db.Session, userID string, before time.Time) (int64, error) {
	return New(s.Q()).UnkeepMemberTriggers(ctx, UnkeepMemberTriggersParams{WorkspaceID: s.Workspace().ID(), CreatedBy: userID,
		Before: naive(before)})
}

// ToPark is the member's triggers not yet stopped for a new owner.
func (MemberWork) ToPark(ctx context.Context, s db.Session, userID string, before time.Time) ([]domain.Trigger, error) {
	rows, err := New(s.Q()).MemberTriggersToPark(ctx, MemberTriggersToParkParams{WorkspaceID: s.Workspace().ID(), CreatedBy: userID,
		Before: naive(before)})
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
func (MemberWork) StopSources(ctx context.Context, s db.Session, userID string, at, before time.Time) (int64, error) {
	return New(s.Q()).StopMemberSources(ctx, StopMemberSourcesParams{At: tz(at), WorkspaceID: s.Workspace().ID(), CreatedBy: userID,
		Before: naive(before)})
}

// PauseSubscriptions pauses the member's processors, forwards and outside deliveries, and
// answers the streams they read.
func (MemberWork) PauseSubscriptions(ctx context.Context, s db.Session, userID string, now, before time.Time) ([]string, error) {
	ids, err := New(s.Q()).PauseMemberSubscriptions(ctx, PauseMemberSubscriptionsParams{Now: naive(now), WorkspaceID: s.Workspace().ID(),
		CreatedBy: userID, Before: naive(before)})
	if err != nil {
		return nil, err
	}
	streams := make([]string, 0, len(ids))
	for _, id := range ids {
		if !slices.Contains(streams, id.String()) {
			streams = append(streams, id.String())
		}
	}
	return streams, nil
}

// TakeOver makes userID the creator of the trigger and of its stream subscription and clears
// its kept mark; false when the workspace has no such trigger.
func (MemberWork) TakeOver(ctx context.Context, s db.Session, triggerID uuid.UUID, userID string, now time.Time) (bool, error) {
	q := New(s.Q())
	ws := s.Workspace().ID()
	n, err := q.TakeOverTrigger(ctx, TakeOverTriggerParams{CreatedBy: userID, Now: naive(now), WorkspaceID: ws, ID: triggerID})
	if err != nil || n == 0 {
		return false, err
	}
	_, err = q.TakeOverTriggerSubscription(ctx, TakeOverTriggerSubscriptionParams{CreatedBy: userID, WorkspaceID: ws,
		TriggerID: uuid.NullUUID{UUID: triggerID, Valid: true}})
	return err == nil, err
}

// ResumeSource clears a source's stop and makes userID its creator; false when the stream has no such source.
func (MemberWork) ResumeSource(ctx context.Context, s db.Session, streamID, id uuid.UUID, userID string, now time.Time) (domain.Source, bool, error) {
	r, err := New(s.Q()).ResumeSource(ctx, ResumeSourceParams{CreatedBy: userID, Now: naive(now), WorkspaceID: s.Workspace().ID(),
		StreamID: streamID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Source{}, false, nil
	}
	if err != nil {
		return domain.Source{}, false, err
	}
	return ToSource(r), true, nil
}
