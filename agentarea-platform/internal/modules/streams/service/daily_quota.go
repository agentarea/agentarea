package service

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/events"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/domain"
)

// QuotaNoticePrefix and QuotaNoticeWindow are the dedup of daily-limit notices: one per limit and
// stage in the window.
const (
	QuotaNoticePrefix = "event-quota-notice"
	QuotaNoticeWindow = 24 * time.Hour
)

// quotaNoticeHold outlasts writing one notice to the outbox.
const quotaNoticeHold = time.Minute

// quotaNotice is a daily limit an event found nearly or wholly used.
type quotaNotice struct {
	kind  string
	scope string
	id    string
	used  int
	limit int
	in    intake
}

// admitDaily counts an event a source brought against the daily limits: ErrQuotaExceeded past
// one. refund gives the count back and is for an event that was not recorded after all. Not
// counted: a repeat of an event already taken, and a gap, which the platform writes itself and
// which must not take the room its source's items wait for.
func (s *Service) admitDaily(ctx context.Context, in intake, eventID string) (refund func(), err error) {
	limits, none := s.d.Settings.Daily, func() {}
	if s.d.Quota == nil || limits == (domain.DailyLimits{}) || in.kindOverride == domain.GapKind {
		return none, nil
	}
	if seen, err := s.d.Dedup.Contains(ctx, eventID); err != nil || seen {
		return none, err
	}
	use, err := s.d.Quota.AdmitDaily(ctx, in.src.WorkspaceID, in.src.ID, limits)
	if err != nil {
		return none, err
	}
	for _, n := range []quotaNotice{
		{kind: quotaStage(use.Source, use.SourceOver, limits.Source), scope: "source", id: in.src.ID, used: use.Source, limit: limits.Source, in: in},
		{kind: quotaStage(use.Workspace, use.WorkspaceOver, limits.Workspace), scope: "workspace", id: in.src.WorkspaceID, used: use.Workspace, limit: limits.Workspace, in: in},
	} {
		if n.kind != "" && in.notices != nil {
			*in.notices = append(*in.notices, n)
		}
	}
	switch {
	case use.SourceOver:
		return none, domain.Fail(domain.ErrQuotaExceeded, fmt.Sprintf("Source %s exceeded %d events in 24 hours", in.src.ID, limits.Source))
	case use.WorkspaceOver:
		return none, domain.Fail(domain.ErrQuotaExceeded, fmt.Sprintf("The sources of workspace %s exceeded %d events in 24 hours", in.src.WorkspaceID, limits.Workspace))
	}
	return func() {
		if err := s.d.Quota.RefundDaily(ctx, in.src.WorkspaceID, in.src.ID, limits); err != nil {
			s.log.ErrorContext(ctx, "An event that was not recorded stays counted against the daily limits", "source_id", in.src.ID, "error", err)
		}
	}, nil
}

func quotaStage(used int, over bool, limit int) string {
	switch {
	case over:
		return events.SourceQuotaReached
	case limit > 0 && used*10 >= limit*8:
		return events.SourceQuotaNear
	}
	return ""
}

// announceQuota writes each notice to the outbox once per window. It opens its own transaction, so
// it runs after the intake's has ended. A notice that could not be written is left to the next
// event past the same mark: the event it came with is already decided.
func (s *Service) announceQuota(ctx context.Context, ws scope.Workspace, notices []quotaNotice) {
	if s.d.QuotaNotices == nil {
		return
	}
	ctx = context.WithoutCancel(ctx)
	for _, n := range notices {
		key := n.scope + ":" + n.id + ":" + n.kind
		log := s.log.With("source_id", n.in.src.ID, "stream_id", n.in.src.StreamID, "limit_of", n.scope, "used", n.used, "limit", n.limit)
		first, err := s.d.QuotaNotices.Claim(ctx, key, quotaNoticeHold)
		if err != nil {
			log.ErrorContext(ctx, "A daily event limit notice could not be claimed", "error", err)
			continue
		}
		if !first {
			continue
		}
		log.WarnContext(ctx, "Daily event limit", "stage", n.kind)
		err = s.d.DB.Write(ctx, ws, func(ctx context.Context, sess db.Session) error {
			id, err := uuid.Parse(n.in.src.StreamID)
			if err != nil {
				return err
			}
			stream, ok, err := s.ss.GetStream(ctx, sess, id)
			if err != nil || !ok {
				return err
			}
			return events.Publish(ctx, sess, n.in.src.CreatedBy, events.NewEnvelope(n.kind, map[string]any{
				"workspace_id": ws.ID(), "stream_id": n.in.src.StreamID, "stream_name": stream.Name, "source_id": n.in.src.ID,
				"source_name": n.in.entry.Name, "created_by": n.in.src.CreatedBy, "limit_of": n.scope, "used": n.used, "limit": n.limit,
				"aggregate_id": n.in.src.StreamID, "aggregate_type": "stream",
			}))
		})
		if err != nil {
			log.ErrorContext(ctx, "A daily event limit notice was not written; the next event tries again", "error", err)
			if err := s.d.QuotaNotices.Release(ctx, key); err != nil {
				log.ErrorContext(ctx, "The claim of a daily event limit notice was not released", "error", err)
			}
			continue
		}
		if err := s.d.QuotaNotices.Keep(ctx, key); err != nil {
			log.ErrorContext(ctx, "A daily event limit notice was not recorded; another may follow", "error", err)
		}
	}
}
