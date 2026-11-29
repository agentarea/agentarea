package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	identityapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/store"
)

// removedReason is why a trigger whose creator's removal stopped it was parked.
const removedReason = "its creator was removed from the workspace"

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
// the member's triggers kept so the fire-time check passes them; stop takes the marks back.
func (s *Service) RecordRemovalChoice(ctx context.Context, sess db.Session, userID, by, work string) error {
	switch work {
	case identityapi.WorkKeep:
		_, err := store.MemberWork{}.Keep(ctx, sess, userID, by, s.now())
		return err
	case identityapi.WorkStop:
		_, err := store.MemberWork{}.Unkeep(ctx, sess, userID)
		return err
	}
	return fmt.Errorf("removal choice %q is neither %s nor %s", work, identityapi.WorkKeep, identityapi.WorkStop)
}

// MembershipEndedHandler is the outbox relay's side of a removal in streams: keep (or an event
// from before removals carried the choice) marks the member's triggers kept; stop parks them and
// stops their stream sources. Both change nothing when run again.
func (s *Service) MembershipEndedHandler(ctx context.Context, sess db.Session, e identityapi.MembershipEnded) error {
	if e.Work != identityapi.WorkStop {
		_, err := store.MemberWork{}.Keep(ctx, sess, e.UserID, e.RemovedBy, s.now())
		return err
	}
	if _, err := (store.MemberWork{}).Unkeep(ctx, sess, e.UserID); err != nil {
		return err
	}
	ts, err := store.MemberWork{}.ToPark(ctx, sess, e.UserID)
	if err != nil {
		return err
	}
	actor := firstOf(e.RemovedBy, e.UserID)
	for _, t := range ts {
		batches, err := s.park(ctx, sess, t, actor, removedReason, true)
		if err != nil {
			return err
		}
		s.CancelBatches(ctx, t.ID, batches)
		t.IsActive = false
		s.applySchedule(ctx, t)
	}
	if len(ts) > 0 {
		s.log.InfoContext(ctx, "Triggers stopped: their creator was removed", "user_id", e.UserID, "triggers", len(ts))
	}
	_, err = store.MemberWork{}.StopSources(ctx, sess, e.UserID, s.now())
	return err
}

// park switches t off for a new owner in sess: needs_new_owner set, its stream subscription
// paused and, with closeBatches, its open batches closed. It returns the batch workflows to
// cancel; the caller pauses its cron schedule.
func (s *Service) park(ctx context.Context, sess db.Session, t domain.Trigger, actor, why string, closeBatches bool) ([]string, error) {
	var batches []string
	if closeBatches {
		var err error
		if batches, err = s.CloseOpenBatches(ctx, sess, t, why); err != nil {
			return nil, err
		}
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

// errNoOwners: the fire-time check on a trigger's creator needs the workspace owners.
var errNoOwners = errors.New("a trigger cannot fire unattended without the workspace owners to check its creator against")

// creatorLost is the check before a firing nobody pressed: a trigger whose creator is no longer
// the workspace's owner or member, or may no longer run its agent, does not fire and is parked
// for a new owner, unless whoever removed its creator chose to keep it running.
func (f firer) creatorLost(ctx context.Context) (bool, Firing, error) {
	t := f.t
	if t.KeptAt != nil {
		return false, Firing{}, nil
	}
	if f.s.d.Owners == nil {
		return false, Firing{}, errNoOwners
	}
	may, err := f.s.mayRun(ctx, t.CreatedBy, f.ws.ID(), t.AgentID)
	if err != nil || may {
		return false, Firing{}, err
	}
	reason := fmt.Sprintf("needs_owner: %s, who set this trigger up, is no longer in the workspace or may not run agent %s", t.CreatedBy, t.AgentID)
	if err := f.s.d.DB.Write(ctx, f.ws, func(ctx context.Context, sess db.Session) error {
		_, err := f.s.park(ctx, sess, t, t.CreatedBy, reason, false)
		return err
	}); err != nil {
		return true, Firing{}, err
	}
	parked := t
	parked.IsActive = false
	f.s.applySchedule(ctx, parked)
	f.s.log.WarnContext(ctx, "Trigger stopped: its creator may no longer run it", "trigger_id", t.ID, "created_by", t.CreatedBy)
	ex, err := f.record(ctx, ExecSkipped, reason, "", 0)
	return true, Firing{Outcome: OutcomeSkipped, Reason: reason, Execution: ex}, err
}
