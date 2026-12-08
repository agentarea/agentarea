package service

import (
	"context"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/domain"
)

const (
	// sessionPage is how many earlier events of a session the conversation gate reads at a time.
	sessionPage = 100
	// sessionScan is the most it reads looking for the turn that opened the conversation.
	sessionScan = 2000
)

// ConversationRefusal is why event e takes no turn with trigger t's agent, "" when it does: the
// conversation rules of the event's source type, read against the earlier events of its session.
// A source type with no conversation rules takes every event.
func (s *Service) ConversationRefusal(ctx context.Context, ws scope.Workspace, t domain.Trigger, e domain.Event) (string, error) {
	if e.SourceType == nil {
		return "", nil
	}
	entry, ok, err := s.SourceTypeEntry(ctx, *e.SourceType)
	if err != nil || !ok || entry.Conversation == nil {
		return "", err
	}
	current, err := s.eventContext(ctx, e)
	if err != nil {
		return "", err
	}
	conversing := e.SessionKey != nil && continuesSessions(t.Session, &entry)
	return entry.Conversation.Refusal(current, conversing, s.sessionHistory(ctx, ws, e))
}

func (s *Service) eventContext(ctx context.Context, e domain.Event) (domain.TemplateContext, error) {
	body, err := s.EventBody(ctx, e)
	if err != nil {
		return domain.TemplateContext{}, err
	}
	tc := domain.EventContext(e.Data)
	tc.Body = body
	return tc, nil
}

// sessionHistory yields the events of e's session in its stream that came before it, newest
// first, a page at a time and no further than the gate reads.
func (s *Service) sessionHistory(ctx context.Context, ws scope.Workspace, e domain.Event) domain.History {
	return func(yield func(domain.TemplateContext, error) bool) {
		var before *int64
		for scanned := 0; scanned < sessionScan; {
			var page []domain.RecordedEvent
			err := s.read(ctx, ws, func(sess db.Session) error {
				var err error
				page, err = s.ss.Feed(ctx, sess, domain.FeedFilter{StreamID: &e.StreamID, SessionKey: e.SessionKey},
					[]string{e.StreamID}, before, sessionPage)
				return err
			})
			if err != nil {
				yield(domain.TemplateContext{}, err)
				return
			}
			for _, r := range page {
				scanned++
				if r.ID == e.ID || r.ReceivedAt.After(e.ReceivedAt) {
					continue
				}
				tc, err := s.eventContext(ctx, r.Event)
				if !yield(tc, err) || err != nil {
					return
				}
			}
			if len(page) < sessionPage {
				return
			}
			last := page[len(page)-1].Sequence
			before = &last
		}
	}
}
