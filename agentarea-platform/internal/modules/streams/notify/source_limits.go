package notify

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"strings"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/events"
	identityapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/api"
)

// SourceLimits mails about the daily event limits: a source's to whoever added it, a workspace's
// to its owner.
type SourceLimits struct {
	Owners identityapi.WorkspaceOwners
	Graph  authz.Checker
	Slugs  identityapi.WorkspaceSlugs
	Mail   identityapi.UserMail
	Sent   events.Dedup
	// AppURL is the webapp's public base (AGENTAREA_APP_URL).
	AppURL string
	Log    *slog.Logger
}

// Handle consumes stream_source.quota_near and stream_source.quota_reached, each written once a
// day per limit; an error redelivers the event.
func (n *SourceLimits) Handle(ctx context.Context, e events.IntegrationEvent) error {
	text := func(k string) string { v, _ := e.Data[k].(string); return v }
	workspace, stream, to := text("workspace_id"), text("stream_id"), text("created_by")
	if workspace == "" || stream == "" {
		return fmt.Errorf("%w: event %s names no workspace or stream", events.ErrUnprocessable, e.ID)
	}
	whole := text("limit_of") == "workspace"
	if whole {
		owner, ok, err := n.Owners.Owner(ctx, workspace)
		if err != nil {
			return fmt.Errorf("owner of workspace %s: %w", workspace, err)
		}
		if !ok {
			return nil
		}
		to = owner
	}
	log := n.Log.With("stream_id", stream, "user_id", to, "event_id", e.ID)
	readable, err := n.Graph.Check(ctx, authz.UserSubject(to), authz.CanRead, authz.TypeResource, stream)
	if err != nil {
		return fmt.Errorf("may %s read %s: %w", to, stream, err)
	}
	if !readable {
		log.InfoContext(ctx, "The person a daily event limit concerns may not read the stream; not mailed")
		return nil
	}
	return once(ctx, n.Sent, log, "limit:"+e.ID, func() error {
		slug, err := n.Slugs.Slug(ctx, workspace)
		if err != nil {
			return fmt.Errorf("slug of workspace %s: %w", workspace, err)
		}
		page := strings.TrimRight(n.AppURL, "/") + "/w/" + url.PathEscape(slug) + "/events/" + url.PathEscape(stream)
		return n.Mail.MailUser(ctx, to, limitLetter(e, whole, text("source_name"), text("stream_name"), page))
	})
}

func limitLetter(e events.IntegrationEvent, whole bool, source, stream, page string) identityapi.Mail {
	what, who := "“"+stream+"”", source+" sent "+fmt.Sprint(e.Data["used"])+" events to “"+stream+"”"
	refused := "New events from it are"
	if whole {
		what, who = "Your workspace", "The sources of your workspace sent "+fmt.Sprint(e.Data["used"])+" events"
		refused = "New events from them are"
	}
	limit := " in the last 24 hours. The limit is " + fmt.Sprint(e.Data["limit"]) + "."
	if e.Type == events.SourceQuotaReached {
		return letter(what+" reached its daily event limit", who+limit,
			refused+" refused now. They are taken again as earlier ones pass out of the 24 hours.", "Open the stream", page)
	}
	return letter(what+" is close to its daily event limit", who+limit,
		refused+" refused past the limit. If this many is unexpected, check what sends them.", "Open the stream", page)
}
