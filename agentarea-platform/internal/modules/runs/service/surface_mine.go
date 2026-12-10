package service

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sort"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

// EnterFunc is p acting in the workspace workspaceID names (Gate.EnterWorkspace).
type EnterFunc func(ctx context.Context, p authn.Principal, workspaceID string) (authn.Caller, error)

// readableWorkspaces is p acting in each workspace whose inbox and task list
// it reads, or in the one workspace names when it names one. A workspace p
// reaches through shared folders only is never in AccessibleWorkspaces: those
// routes refuse it there, so these leave it out, and refuse it when named.
// The membership graph can still name a workspace the database no longer
// holds; the gate finds it unreachable, so p does not read it and it is left
// out too. Any other refusal fails the read.
func readableWorkspaces(ctx context.Context, log *slog.Logger, p authn.Principal, workspace string, enter EnterFunc) ([]authn.Caller, error) {
	var unreachable *scope.UnreachableError
	if workspace != "" {
		c, err := enter(ctx, p, workspace)
		if errors.As(err, &unreachable) {
			return nil, httpx.HTTPError(http.StatusForbidden, authn.DetailNotAMember)
		}
		if err != nil {
			return nil, err
		}
		return []authn.Caller{c}, nil
	}
	out := make([]authn.Caller, 0, len(p.AccessibleWorkspaces))
	for _, id := range p.AccessibleWorkspaces {
		c, err := enter(ctx, p, id)
		if errors.As(err, &unreachable) {
			log.WarnContext(ctx, "A workspace the caller is a member of does not exist; left out of their inbox and tasks", "workspace_id", id, "user_id", p.UserID)
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

// MyInbox is what waits on p in every workspace it reads, newest first: the
// tasks each inbox lists and the tool calls waiting for approval, at most
// perWorkspace of each from one workspace; only workspace's when it names one.
func (s *Surface) MyInbox(ctx context.Context, p authn.Principal, enter EnterFunc, workspace string, perWorkspace int) (wirejson.Object, error) {
	callers, err := readableWorkspaces(ctx, s.d.Log, p, workspace, enter)
	if err != nil {
		return nil, err
	}
	pending := "pending"
	tasks, calls := []wirejson.Object{}, []wirejson.Object{}
	for _, c := range callers {
		items, _, err := s.inboxItems(ctx, c, api.InboxStatuses(), uuid.NullUUID{}, 1, perWorkspace)
		if err != nil {
			return nil, err
		}
		for _, it := range items {
			tasks = append(tasks, withWorkspace(c, "task", it))
		}
		approvals, _, err := s.approvalItems(ctx, c, &pending, 1, perWorkspace)
		if err != nil {
			return nil, s.internal(ctx, "Failed to get tool call approvals", err)
		}
		for _, it := range approvals {
			calls = append(calls, withWorkspace(c, "approval", it))
		}
	}
	newestFirst(tasks, "task")
	newestFirst(calls, "approval")
	return wirejson.Object{{Key: "tasks", Value: tasks}, {Key: "tool_calls", Value: calls}}, nil
}

// MyTasks is the newest q.Limit tasks across every workspace p reads, or in
// the one workspace names.
// Offset, CreatedBy and Search are not read: one workspace's page says
// nothing about where the next starts in the merged list.
func (s *Surface) MyTasks(ctx context.Context, p authn.Principal, enter EnterFunc, workspace string, q TaskQuery) ([]wirejson.Object, error) {
	callers, err := readableWorkspaces(ctx, s.d.Log, p, workspace, enter)
	if err != nil {
		return nil, err
	}
	out := []wirejson.Object{}
	for _, c := range callers {
		items, err := s.ListTasks(authn.WithCaller(ctx, c), TaskQuery{Statuses: q.Statuses, Limit: q.Limit, TopLevel: q.TopLevel})
		if err != nil {
			return nil, err
		}
		for _, it := range items {
			out = append(out, withWorkspace(c, "task", it))
		}
	}
	newestFirst(out, "task")
	if len(out) > q.Limit {
		out = out[:q.Limit]
	}
	return out, nil
}

// withWorkspace is v under key, with the workspace c acts in.
func withWorkspace(c authn.Caller, key string, v any) wirejson.Object {
	return wirejson.Object{
		{Key: "workspace_id", Value: c.Workspace.ID()},
		{Key: "workspace_slug", Value: c.Workspace.Slug()},
		{Key: key, Value: v},
	}
}

// newestFirst sorts entries by the created_at (PyISO) of the object under
// key, newest first; ties keep the order they came in.
func newestFirst(entries []wirejson.Object, key string) {
	created := func(o wirejson.Object) time.Time {
		inner, _ := o.Get(key)
		v, _ := getObj(inner, "created_at")
		str, _ := v.(string)
		t, _ := time.Parse(time.RFC3339Nano, str)
		return t
	}
	sort.SliceStable(entries, func(i, j int) bool {
		return created(entries[i]).After(created(entries[j]))
	})
}
