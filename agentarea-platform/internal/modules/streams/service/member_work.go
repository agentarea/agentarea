package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	identityapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/store"
)

// removedReason is why a trigger whose creator's removal stopped it was parked.
const removedReason = "its creator was removed from the workspace"

// errNoMemberships: the fire-time check and a removal's handler read who belongs to a workspace.
var errNoMemberships = errors.New("streams needs identity's memberships to check a trigger's creator, which are not wired")

// MemberWork is how many of the member's triggers are active and of their stream sources run in ws.
func (s *Service) MemberWork(ctx context.Context, ws scope.Workspace, userID string) (triggers, sources int, err error) {
	err = s.read(ctx, ws, func(sess db.Session) error {
		t, src, err := store.MemberWork{}.Counts(ctx, sess, userID)
		triggers, sources = int(t), int(src)
		return err
	})
	return triggers, sources, err
}

// RecordRemovalChoice writes, in the removal's transaction, what the remover by chose: keep marks
// the member's triggers kept so the fire-time check passes them while the member is gone; stop
// takes the marks back.
func (s *Service) RecordRemovalChoice(ctx context.Context, sess db.Session, userID, by, work string) error {
	now := s.now()
	switch work {
	case identityapi.WorkKeep:
		_, err := store.MemberWork{}.Keep(ctx, sess, userID, by, now, now)
		return err
	case identityapi.WorkStop:
		_, err := store.MemberWork{}.Unkeep(ctx, sess, userID, now)
		return err
	}
	return fmt.Errorf("removal choice %q is neither %s nor %s", work, identityapi.WorkKeep, identityapi.WorkStop)
}

// MembershipEndedHandler is the outbox relay's side of a removal in streams: keep (or an event
// from before removals carried the choice) marks the member's triggers kept; stop parks them and
// stops their stream sources, processors, forwards and outside deliveries. A removal that no longer stands (the member is back, or was
// removed again since) changes nothing, and what they created after it is never touched. Both
// change nothing when run again.
func (s *Service) MembershipEndedHandler(ctx context.Context, sess db.Session, e identityapi.MembershipEnded) error {
	if s.d.Members == nil {
		return errNoMemberships
	}
	stands, err := s.d.Members.Ended(ctx, sess, e)
	if err != nil || !stands {
		return err
	}
	if e.Work != identityapi.WorkStop {
		_, err := store.MemberWork{}.Keep(ctx, sess, e.UserID, e.RemovedBy, s.now(), e.OccurredAt)
		return err
	}
	if _, err := (store.MemberWork{}).Unkeep(ctx, sess, e.UserID, e.OccurredAt); err != nil {
		return err
	}
	ts, err := store.MemberWork{}.ToPark(ctx, sess, e.UserID, e.OccurredAt)
	if err != nil {
		return err
	}
	actor := firstOf(e.RemovedBy, e.UserID)
	for _, t := range ts {
		if err := s.parkNow(ctx, sess, t, actor, removedReason, ""); err != nil {
			return err
		}
	}
	if len(ts) > 0 {
		s.log.InfoContext(ctx, "Triggers stopped: their creator was removed", "user_id", e.UserID, "triggers", len(ts))
	}
	if _, err := (store.MemberWork{}).StopSources(ctx, sess, e.UserID, s.now(), e.OccurredAt); err != nil {
		return err
	}
	streams, err := store.MemberWork{}.PauseSubscriptions(ctx, sess, e.UserID, s.now(), e.OccurredAt)
	if err != nil {
		return err
	}
	for _, id := range streams {
		if err := subscriptionsChanged(ctx, sess, actor, id); err != nil {
			return err
		}
	}
	return nil
}

// parkNow parks t in sess, then cancels the batches it closed and pauses its cron schedule. The
// batch workflow named by firing, the one firing t now, is left to settle its own events.
func (s *Service) parkNow(ctx context.Context, sess db.Session, t domain.Trigger, actor, why, firing string) error {
	batches, err := s.park(ctx, sess, t, actor, why, firing)
	if err != nil {
		return err
	}
	s.CancelBatches(ctx, t.ID, batches)
	t.IsActive = false
	s.applySchedule(ctx, t)
	return nil
}

// park switches t off for a new owner in sess: needs_new_owner set, its stream subscription
// paused and its open batches but the firing one closed. It returns the batch workflows to cancel.
func (s *Service) park(ctx context.Context, sess db.Session, t domain.Trigger, actor, why, firing string) ([]string, error) {
	batches, err := s.closeBatchesBut(ctx, sess, t, why, firing)
	if err != nil {
		return nil, err
	}
	if _, err := (store.Router{}).MarkNeedsNewOwner(ctx, sess, t.ID, s.now()); err != nil {
		return nil, err
	}
	u, err := uuid.Parse(t.ID)
	if err != nil {
		return nil, err
	}
	b, err := s.st.Binding(ctx, sess, u)
	if err != nil || b == nil {
		return batches, err
	}
	if _, err := s.st.SetSubscriptionStatus(ctx, sess, u, subStatus(false)); err != nil {
		return nil, err
	}
	return batches, subscriptionsChanged(ctx, sess, actor, b.StreamID)
}

// creatorLost is the check before a firing nobody pressed. A trigger whose creator still owns
// the workspace or holds a membership in it fires; one whose creator is gone fires only when
// whoever removed them chose to keep it; any other does not fire and is parked for a new owner.
func (f firer) creatorLost(ctx context.Context) (bool, Firing, error) {
	t := f.t
	if f.s.d.Members == nil {
		return false, Firing{}, errNoMemberships
	}
	reason := fmt.Sprintf("needs_owner: %s, who set this trigger up, is no longer in the workspace", t.CreatedBy)
	var parked bool
	if err := f.s.d.DB.Write(ctx, f.ws, func(ctx context.Context, sess db.Session) error {
		belongs, err := f.s.d.Members.Belongs(ctx, sess.Q(), f.ws.ID(), t.CreatedBy)
		if err != nil || belongs || t.KeptAt != nil {
			return err
		}
		parked = true
		return f.s.parkNow(ctx, sess, t, t.CreatedBy, reason, f.r.BatchWorkflowID)
	}); err != nil || !parked {
		return parked, Firing{}, err
	}
	f.s.log.WarnContext(ctx, "Trigger stopped: its creator is no longer in the workspace", "trigger_id", t.ID, "created_by", t.CreatedBy)
	ex, err := f.record(ctx, ExecSkipped, reason, "", 0)
	return true, Firing{Outcome: OutcomeSkipped, Reason: reason, Execution: ex}, err
}

// takeOver hands a trigger whose creator is gone to c, who is switching it on: c becomes its
// creator and its subscription's principal, its kept mark is cleared, and the audit records
// both owners. In the switch's transaction.
func (s *Service) takeOver(ctx context.Context, sess db.Session, c authn.Caller, t domain.Trigger) error {
	u, err := uuid.Parse(t.ID)
	if err != nil {
		return err
	}
	ok, err := store.MemberWork{}.TakeOver(ctx, sess, u, c.UserID, s.now())
	if err != nil {
		return err
	}
	if !ok {
		return domain.ErrNotFound
	}
	s.auditWith(ctx, sess, c, "trigger.take_over", "trigger", t.ID, map[string]any{"previous_owner": t.CreatedBy, "new_owner": c.UserID})
	return nil
}

// creatorGone is whether userID neither owns sess's workspace nor holds a membership in it.
func (s *Service) creatorGone(ctx context.Context, sess db.Session, userID string) (bool, error) {
	if s.d.Members == nil {
		return false, errNoMemberships
	}
	belongs, err := s.d.Members.Belongs(ctx, sess.Q(), sess.Workspace().ID(), userID)
	return !belongs, err
}

// takeOverIfGone hands t to c when c switches it on from off and its creator is gone.
func (s *Service) takeOverIfGone(ctx context.Context, sess db.Session, c authn.Caller, t domain.Trigger) error {
	if t.IsActive {
		return nil
	}
	gone, err := s.creatorGone(ctx, sess, t.CreatedBy)
	if err != nil || !gone {
		return err
	}
	return s.takeOver(ctx, sess, c, t)
}

// ResumeSource starts a stream source stopped by its creator's removal again; a source whose
// creator is gone becomes the caller's. It needs edit on the stream, like changing the source;
// a webhook source keeps its URL. A source that runs is returned as it is.
func (s *Service) ResumeSource(ctx context.Context, streamID, sourceID string) (domain.Source, error) {
	c, err := callerOf(ctx)
	if err != nil {
		return domain.Source{}, err
	}
	if err := s.perms.Require(ctx, c, "edit", "stream", streamID); err != nil {
		return domain.Source{}, err
	}
	stream, sid, err := sourceIDs(streamID, sourceID)
	if err != nil {
		return domain.Source{}, err
	}
	var out domain.Source
	err = s.d.DB.Write(ctx, c.Workspace, func(ctx context.Context, sess db.Session) error {
		src, ok, err := s.ss.GetSource(ctx, sess, stream, sid)
		if err != nil {
			return err
		}
		if !ok {
			return domain.SourceNotFound(sourceID)
		}
		owner := src.CreatedBy
		gone, err := s.creatorGone(ctx, sess, owner)
		if err != nil {
			return err
		}
		if gone {
			owner = c.UserID
		}
		if src.StoppedAt == nil && owner == src.CreatedBy {
			out = src
			return nil
		}
		if out, ok, err = (store.MemberWork{}).ResumeSource(ctx, sess, stream, sid, owner, s.now()); err != nil {
			return err
		}
		if !ok {
			return domain.SourceNotFound(sourceID)
		}
		extra := map[string]any{"stream_id": streamID}
		if owner != src.CreatedBy {
			extra["previous_owner"], extra["new_owner"] = src.CreatedBy, owner
		}
		s.auditWith(ctx, sess, c, "stream_source.resume", "stream_source", sourceID, extra)
		return nil
	})
	return out, err
}
