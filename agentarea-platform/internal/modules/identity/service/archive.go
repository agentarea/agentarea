package service

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/events"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/domain"
)

// ArchiveWorkspace closes the workspace ref (its id or slug) names: from the commit on
// authentication admits nobody to it and nothing starts in it, and the outbox relay cancels what
// still runs. Nothing is deleted. One already archived is returned as it is.
func (s *Service) ArchiveWorkspace(ctx context.Context, p authn.Principal, ref string) (WorkspaceView, error) {
	return s.setArchived(ctx, p, ref, true)
}

// RestoreWorkspace opens an archived workspace again with everything it had. Runs cancelled by
// archiving stay cancelled.
func (s *Service) RestoreWorkspace(ctx context.Context, p authn.Principal, ref string) (WorkspaceView, error) {
	return s.setArchived(ctx, p, ref, false)
}

func (s *Service) setArchived(ctx context.Context, p authn.Principal, ref string, archive bool) (WorkspaceView, error) {
	verb, action := "restore workspaces", "workspace.restore"
	if archive {
		verb, action = "archive workspaces", "workspace.archive"
	}
	if err := authn.EnsureScope(p, authn.ScopeWorkspaces, verb); err != nil {
		return WorkspaceView{}, err
	}
	w, err := s.archivable(ctx, p, ref)
	if err != nil {
		return WorkspaceView{}, err
	}
	ws, err := scope.NewWorkspace(w.ID, w.Slug)
	if err != nil {
		return WorkspaceView{}, err
	}
	var at *time.Time
	if archive {
		now := s.d.Now()
		at = &now
	}
	var changed bool
	err = s.d.DB.Write(ctx, ws, func(ctx context.Context, sess db.Session) error {
		var err error
		if w, changed, err = s.d.Store.SetArchived(ctx, sess, at, p.UserID, s.local()); err != nil || !changed || !archive {
			return err
		}
		return s.d.Outbox(ctx, sess, p.UserID, events.NewEnvelope(api.WorkspaceArchivedEvent, api.WorkspaceArchivedData(w.ID, p.UserID)))
	})
	if err != nil {
		return WorkspaceView{}, err
	}
	if changed {
		c := authn.Caller{Principal: p, Workspace: ws}
		if err := s.audit(ctx, c, action, "workspace", w.ID, map[string]any{"resource_name": w.Name}); err != nil {
			return WorkspaceView{}, err
		}
	}
	return s.describe(ctx, p, []string{w.ID}, w)
}

// archivable is the workspace ref names when p may archive it. One that does not exist is refused
// as one p may not archive: the answer never tells an outsider which workspaces there are.
func (s *Service) archivable(ctx context.Context, p authn.Principal, ref string) (domain.Workspace, error) {
	if p.ActsAsAgent() {
		return domain.Workspace{}, authz.ErrNotWorkspaceAdmin
	}
	if s.d.Reader == nil {
		return domain.Workspace{}, fmt.Errorf("%w: no graph reader", domain.ErrMembershipGraphDown)
	}
	q, release, err := s.d.DB.Global().Read(ctx)
	if err != nil {
		return domain.Workspace{}, err
	}
	w, ok, err := s.d.Store.WorkspaceByRef(ctx, q, ref)
	release()
	if err != nil {
		return domain.Workspace{}, err
	}
	if !ok {
		return domain.Workspace{}, authz.ErrNotWorkspaceAdmin
	}
	allowed, err := s.d.Reader.Check(ctx, authz.UserSubject(p.UserID), authz.WorkspacesArchive, authz.TypeWorkspace, w.ID)
	if err != nil {
		return domain.Workspace{}, s.graphDown(ctx, err)
	}
	if !allowed {
		return domain.Workspace{}, authz.ErrNotWorkspaceAdmin
	}
	return w, nil
}

// ArchivedWorkspaces is the archived workspaces p may restore, each checked in the graph.
func (s *Service) ArchivedWorkspaces(ctx context.Context, p authn.Principal) ([]WorkspaceView, error) {
	if p.ActsAsAgent() || p.Credential == nil || !p.Credential.Grants(authn.ScopeWorkspaces) {
		return []WorkspaceView{}, nil
	}
	rows, err := s.workspacesOf(ctx, p)
	if err != nil {
		return nil, err
	}
	rows = slices.DeleteFunc(rows, func(w domain.Workspace) bool { return w.ArchivedAt == nil })
	if len(rows) == 0 {
		return []WorkspaceView{}, nil
	}
	if s.d.Reader == nil {
		return nil, fmt.Errorf("%w: no graph reader", domain.ErrMembershipGraphDown)
	}
	ids := make([]string, len(rows))
	for i, w := range rows {
		ids[i] = w.ID
	}
	allowed, err := authz.AllowedOf(ctx, s.d.Reader, authz.UserSubject(p.UserID), authz.WorkspacesArchive, authz.TypeWorkspace, ids)
	if err != nil {
		return nil, s.graphDown(ctx, err)
	}
	out := make([]WorkspaceView, 0, len(allowed))
	for _, w := range rows {
		if !slices.Contains(allowed, w.ID) {
			continue
		}
		v, err := s.describe(ctx, p, allowed, w)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// WorkspaceArchive implements api.WorkspaceArchive.
type WorkspaceArchive struct{ Store WorkspaceRows }

var _ api.WorkspaceArchive = WorkspaceArchive{}

// Archived implements api.WorkspaceArchive.
func (a WorkspaceArchive) Archived(ctx context.Context, q db.Querier, workspaceID string) (bool, error) {
	w, ok, err := a.Store.GetWorkspace(ctx, q, workspaceID)
	return ok && w.ArchivedAt != nil, err
}
