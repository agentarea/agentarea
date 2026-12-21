// Package notify mails people what they need to act on without opening the webapp: today, a task
// they started that failed. It sends through the platform's own mail, so it needs no channel set
// up; who is told is the task's owner, while the graph still lets them read its agent.
package notify

import (
	"context"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"strings"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/events"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	identityapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/api"
	runsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/replies"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/service"
)

// Window is how long after a failure mail its recipient is not mailed again about the same agent.
const Window = 30 * time.Minute

// ThrottlePrefix is the dedup prefix of the window's claims.
const ThrottlePrefix = "failure-mail"

const maxReasonRunes = 1000

// delegated is the origin of a task an agent handed to another: its parent reports the outcome.
const delegated = "agent"

// Tasks reads the task an event names (runs' TaskOutcomes).
type Tasks interface {
	OutcomeTask(ctx context.Context, ws scope.Workspace, id string) (runsapi.OutcomeTask, bool, error)
}

// AgentNames names agents (agents' Lookup).
type AgentNames interface {
	AgentNames(ctx context.Context, ws scope.Workspace, ids []string) (map[string]string, error)
}

// TaskFailures mails the owner of a top-level task that failed: at most once per Window for each
// agent, so an outage that fails every task is one mail, not hundreds.
type TaskFailures struct {
	Tasks    Tasks
	Graph    authz.Checker
	Agents   AgentNames
	Slugs    identityapi.WorkspaceSlugs
	Mail     identityapi.UserMail
	Throttle events.Dedup
	// AppURL is the webapp's public base (AGENTAREA_APP_URL) the mail links the task under.
	AppURL string
	Log    *slog.Logger
}

// Handle is the consumer of tasks.events; an error redelivers the event.
func (n *TaskFailures) Handle(ctx context.Context, e events.IntegrationEvent) error {
	if e.Type != service.TaskFailed {
		return nil
	}
	ws, taskID, err := service.TaskEventScope(e)
	if err != nil {
		return err
	}
	task, ok, err := n.Tasks.OutcomeTask(ctx, ws, taskID)
	if err != nil {
		return err
	}
	switch {
	case !ok:
		n.log().InfoContext(ctx, "Failed task is gone; not mailed", "task_id", taskID, "event_id", e.ID)
		return nil
	case task.OriginType == delegated:
		return nil
	case task.Owner == "":
		n.log().WarnContext(ctx, "Failed task has no owner to mail", "task_id", taskID, "workspace_id", ws.ID())
		return nil
	}
	readable, err := n.Graph.Check(ctx, authz.UserSubject(task.Owner), authz.CanRead, authz.TypeResource, task.AgentID)
	if err != nil {
		return fmt.Errorf("may %s read agent %s: %w", task.Owner, task.AgentID, err)
	}
	if !readable {
		n.log().InfoContext(ctx, "Owner of the failed task may no longer read its agent; not mailed",
			"task_id", taskID, "user_id", task.Owner, "agent_id", task.AgentID)
		return nil
	}
	key := ws.ID() + ":" + task.Owner + ":" + task.AgentID
	first, err := n.Throttle.Claim(ctx, key, Window)
	if err != nil {
		return fmt.Errorf("claim the failure mail window: %w", err)
	}
	if !first {
		return nil
	}
	mail, err := n.compose(ctx, ws, task, e.Data)
	if err == nil {
		err = n.Mail.MailUser(ctx, task.Owner, mail)
	}
	if errors.Is(err, identityapi.ErrNoAddress) {
		n.log().WarnContext(ctx, "Owner of the failed task has no email; not mailed", "task_id", taskID, "user_id", task.Owner)
		return nil
	}
	if err != nil {
		if rerr := n.Throttle.Release(ctx, key); rerr != nil {
			n.log().ErrorContext(ctx, "Failure mail window not released after a failed send; the next failure is mailed after it lapses",
				"task_id", taskID, "user_id", task.Owner, "error", rerr)
		}
		return fmt.Errorf("mail the failure of task %s to %s: %w", taskID, task.Owner, err)
	}
	return nil
}

func (n *TaskFailures) compose(ctx context.Context, ws scope.Workspace, task runsapi.OutcomeTask, data map[string]any) (identityapi.Mail, error) {
	named, err := n.Agents.AgentNames(ctx, ws, []string{task.AgentID})
	if err != nil {
		return identityapi.Mail{}, fmt.Errorf("name agent %s: %w", task.AgentID, err)
	}
	agent := named[task.AgentID]
	if agent == "" {
		agent = "Agent " + task.AgentID
	}
	slug, err := n.Slugs.Slug(ctx, ws.ID())
	if err != nil {
		return identityapi.Mail{}, fmt.Errorf("slug of workspace %s: %w", ws.ID(), err)
	}
	link := replies.TaskPageURL(n.AppURL, slug, task.ID)
	reason := failureReason(data)
	later := fmt.Sprintf("If %s fails again in the next %d minutes, you won't get another email. Those tasks are on the tasks page.",
		agent, int(Window.Minutes()))
	text := agent + " failed a task in " + slug + ".\n\n" +
		"Reason: " + reason + "\n\n" +
		"Open the task: " + link + "\n\n" + later
	h := html.EscapeString
	body := "<p><strong>" + h(agent) + "</strong> failed a task in <strong>" + h(slug) + "</strong>.</p>" +
		`<p><strong>Reason:</strong> ` + h(reason) + "</p>" +
		`<p><a href="` + h(link) + `">Open the task</a></p>` +
		`<p style="color:#666;font-size:12px">` + h(later) + "</p>"
	return identityapi.Mail{Subject: "[" + slug + "] " + agent + " failed a task", Text: text, HTML: body}, nil
}

// failureReason is the error the task ended with, on one line and cut to maxReasonRunes.
func failureReason(data map[string]any) string {
	for _, k := range []string{"error", "failure_reason"} {
		v, _ := data[k].(string)
		if r := []rune(strings.Join(strings.Fields(v), " ")); len(r) > 0 {
			if len(r) > maxReasonRunes {
				return string(r[:maxReasonRunes]) + "…"
			}
			return string(r)
		}
	}
	return "No reason was recorded."
}

func (n *TaskFailures) log() *slog.Logger {
	if n.Log == nil {
		return slog.Default()
	}
	return n.Log
}
