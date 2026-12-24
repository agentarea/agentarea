package streams

import (
	"context"
	"errors"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/events"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/lifecycle"
	identityapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/notify"
)

// FailureMailDeps are what failure mail needs beyond the module's own deps.
type FailureMailDeps struct {
	// Mail is identity's mail to a user; nil when the deployment has no transactional mail.
	Mail identityapi.UserMail
	// Agents names the agent the mail is about (agents' Lookup).
	Agents notify.AgentNames
	// Sent holds what was mailed (prefix notify.ThrottlePrefix).
	Sent events.Dedup
}

// FailureMail is the failure-mail group on the triggers' domain events: whoever set a trigger up
// is mailed when it starts failing and when it is switched off for it; and on the sources' daily
// limits, nearly used and used up. Empty when the deployment has no transactional mail.
func (m *Module) FailureMail(p FailureMailDeps) ([]lifecycle.Component, error) {
	if p.Mail == nil {
		return nil, nil
	}
	switch {
	case m.d.Subscriber == nil, m.d.Graph == nil, m.d.Slugs == nil:
		return nil, errors.New("failure mail needs the subscriber, the graph and the workspaces' slugs")
	case p.Agents == nil, p.Sent == nil, m.d.Owners == nil:
		return nil, errors.New("failure mail needs agents' names, the workspaces' owners and the record of what was mailed")
	case m.d.AppURL == "":
		return nil, errors.New("failure mail needs AGENTAREA_APP_URL to link what failed")
	}
	log := m.log().With("component", "failure mail")
	h := &notify.TriggerFailures{
		Triggers: m.svc, Graph: m.d.Graph, Agents: p.Agents, Slugs: m.d.Slugs,
		Mail: p.Mail, Sent: p.Sent, AppURL: m.d.AppURL, Log: log,
	}
	limits := &notify.SourceLimits{
		Owners: m.d.Owners, Graph: m.d.Graph, Slugs: m.d.Slugs, Mail: p.Mail, Sent: p.Sent, AppURL: m.d.AppURL, Log: log,
	}
	topics := []string{
		events.DomainEventsTopic(events.TriggerFailing), events.DomainEventsTopic(events.TriggerAutoDisabled),
		events.DomainEventsTopic(events.SourceQuotaNear), events.DomainEventsTopic(events.SourceQuotaReached),
	}
	handle := func(ctx context.Context, e events.IntegrationEvent) error {
		if e.Type == events.SourceQuotaNear || e.Type == events.SourceQuotaReached {
			return limits.Handle(ctx, e)
		}
		return h.Handle(ctx, e)
	}
	return []lifecycle.Component{
		eventGroup("triggers-failure-mail", m.d.Subscriber, topics, events.FailureMailGroup, handle,
			func(ctx context.Context, e events.IntegrationEvent) error {
				log.ErrorContext(ctx, "A failure was not mailed after the delivery limit; dead-lettered",
					"event_id", e.ID, "type", e.Type, "subject", e.Subject)
				return nil
			}),
	}, nil
}
