// Package notify mails people what they need to act on without opening the webapp: work an agent
// does unattended that stopped getting done. It goes through the platform's own mail, so it needs
// no channel set up.
package notify

import (
	"context"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/events"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	identityapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/replies"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/service"
)

// Window is how long after a mail that an agent's trigger started failing its recipient gets no
// other about that agent: a trigger that fails every other run is one mail a day. One that keeps
// failing is still mailed when it is switched off.
const Window = 24 * time.Hour

// ThrottlePrefix is the dedup prefix of the mails' claims.
const ThrottlePrefix = "failure-mail"

const maxReasonRunes = 1000

// Triggers reads the trigger an event names; domain.ErrNotFound when it is gone.
type Triggers interface {
	Trigger(ctx context.Context, ws scope.Workspace, id string) (domain.Trigger, error)
}

// AgentNames names agents (agents' Lookup).
type AgentNames interface {
	AgentNames(ctx context.Context, ws scope.Workspace, ids []string) (map[string]string, error)
}

// TriggerFailures mails whoever set a trigger up when it starts failing and when it is switched
// off for failing, never for each failure.
type TriggerFailures struct {
	Triggers Triggers
	Graph    authz.Checker
	Agents   AgentNames
	Slugs    identityapi.WorkspaceSlugs
	Mail     identityapi.UserMail
	Sent     events.Dedup
	// AppURL is the webapp's public base (AGENTAREA_APP_URL).
	AppURL string
	Log    *slog.Logger
}

// Handle consumes trigger.failing and trigger.auto_disabled; an error redelivers the event.
func (n *TriggerFailures) Handle(ctx context.Context, e events.IntegrationEvent) error {
	if e.Type != service.TriggerFailing && e.Type != service.TriggerAutoDisabled {
		return nil
	}
	workspace, _ := e.Data["workspace_id"].(string)
	ws, err := scope.NewWorkspace(workspace, "")
	if err != nil {
		return fmt.Errorf("%w: trigger event %s names no workspace", events.ErrUnprocessable, e.ID)
	}
	t, err := n.Triggers.Trigger(ctx, ws, e.Subject)
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read trigger %s: %w", e.Subject, err)
	}
	to := t.CreatedBy
	if t.KeptBy != nil {
		to = *t.KeptBy
	}
	log := n.Log.With("trigger_id", t.ID, "user_id", to, "event_id", e.ID)
	readable, err := n.Graph.Check(ctx, authz.UserSubject(to), authz.CanRead, authz.TypeResource, t.AgentID)
	if err != nil {
		return fmt.Errorf("may %s read agent %s: %w", to, t.AgentID, err)
	}
	if !readable {
		log.InfoContext(ctx, "Whoever set up the failing trigger may not read its agent; not mailed", "agent_id", t.AgentID)
		return nil
	}
	key := "failing:" + ws.ID() + ":" + to + ":" + t.AgentID
	if e.Type == service.TriggerAutoDisabled {
		key = "disabled:" + e.ID
	}
	first, err := n.Sent.Claim(ctx, key, Window)
	if err != nil {
		return fmt.Errorf("claim the failure mail: %w", err)
	}
	if !first {
		return nil
	}
	mail, err := n.compose(ctx, ws, t, e)
	if err == nil {
		err = n.Mail.MailUser(ctx, to, mail)
	}
	if errors.Is(err, identityapi.ErrNoAddress) {
		log.WarnContext(ctx, "Whoever set up the failing trigger has no email; not mailed")
		return nil
	}
	if err != nil {
		if rerr := n.Sent.Release(ctx, key); rerr != nil {
			log.ErrorContext(ctx, "The claim of a failure mail that was not sent was not released", "error", rerr)
		}
		return fmt.Errorf("mail the failure of trigger %s to %s: %w", t.ID, to, err)
	}
	return nil
}

func (n *TriggerFailures) compose(ctx context.Context, ws scope.Workspace, t domain.Trigger, e events.IntegrationEvent) (identityapi.Mail, error) {
	named, err := n.Agents.AgentNames(ctx, ws, []string{t.AgentID})
	if err != nil {
		return identityapi.Mail{}, fmt.Errorf("name agent %s: %w", t.AgentID, err)
	}
	slug, err := n.Slugs.Slug(ctx, ws.ID())
	if err != nil {
		return identityapi.Mail{}, fmt.Errorf("slug of workspace %s: %w", ws.ID(), err)
	}
	agent := named[t.AgentID]
	if agent == "" {
		agent = "The agent"
	}
	triggerPage := strings.TrimRight(n.AppURL, "/") + "/w/" + url.PathEscape(slug) + "/triggers/" + url.PathEscape(t.ID)
	why := reason(e.Data)

	if e.Type == service.TriggerAutoDisabled {
		return letter("“"+t.Name+"” is switched off",
			agent+" failed “"+t.Name+"” "+fmt.Sprint(e.Data["consecutive_failures"])+" times in a row, so it no longer runs. Fix the cause and turn it back on.",
			why, "Turn it back on", triggerPage), nil
	}
	action, link := "Open the trigger", triggerPage
	if task, _ := e.Data["task_id"].(string); task != "" {
		action, link = "Open the task", replies.TaskPageURL(n.AppURL, slug, task)
	}
	return letter("“"+t.Name+"” failed", agent+" could not finish “"+t.Name+"”.", why, action, link), nil
}

func letter(subject, what, why, action, link string) identityapi.Mail {
	h := html.EscapeString
	return identityapi.Mail{
		Subject: subject,
		Text:    what + "\n\n" + why + "\n\n" + action + ": " + link,
		HTML: "<p>" + h(what) + "</p><blockquote>" + h(why) + "</blockquote>" +
			`<p><a href="` + h(link) + `">` + h(action) + "</a></p>",
	}
}

// reason is the error the failure ended with, on one line and cut to maxReasonRunes.
func reason(data map[string]any) string {
	v, _ := data["error"].(string)
	r := []rune(strings.Join(strings.Fields(v), " "))
	switch {
	case len(r) == 0:
		return "No reason was recorded."
	case len(r) > maxReasonRunes:
		return string(r[:maxReasonRunes]) + "…"
	}
	return string(r)
}
