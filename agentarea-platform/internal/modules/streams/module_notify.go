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
	// Throttle holds each recipient's window per agent (prefix notify.ThrottlePrefix).
	Throttle events.Dedup
}

// FailureMail is the failure-mail group on tasks.events: the owner of a task that failed is told
// by email. Empty when the deployment has no transactional mail.
func (m *Module) FailureMail(p FailureMailDeps) ([]lifecycle.Component, error) {
	if p.Mail == nil {
		return nil, nil
	}
	switch {
	case m.d.Subscriber == nil, m.d.TaskOutcomes == nil, m.d.Graph == nil, m.d.Slugs == nil:
		return nil, errors.New("failure mail needs the subscriber, runs' task reads, the graph and the workspaces' slugs")
	case p.Agents == nil, p.Throttle == nil:
		return nil, errors.New("failure mail needs agents' names and its throttle")
	case m.d.AppURL == "":
		return nil, errors.New("failure mail needs AGENTAREA_APP_URL to link the task")
	}
	log := m.log().With("component", "failure mail")
	h := &notify.TaskFailures{
		Tasks: m.d.TaskOutcomes, Graph: m.d.Graph, Agents: p.Agents, Slugs: m.d.Slugs,
		Mail: p.Mail, Throttle: p.Throttle, AppURL: m.d.AppURL, Log: log,
	}
	return []lifecycle.Component{
		taskEventGroup("tasks-failure-mail", m.d.Subscriber, events.FailureMailGroup, h.Handle,
			func(ctx context.Context, e events.IntegrationEvent) error {
				log.ErrorContext(ctx, "The failure of a task was not mailed to its owner after the delivery limit; dead-lettered",
					"event_id", e.ID, "type", e.Type, "task_id", e.Subject)
				return nil
			}),
	}, nil
}
