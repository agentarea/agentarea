package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/domain"
)

// What a member reaches: every folder of the workspace, or the ones shared with them.
const (
	AccessAll      = "all"
	AccessSelected = "selected"
)

// InvitationAccess is what an invitation promises: the whole workspace, or
// only Grants. Grants may also ride with a whole-workspace invitation.
type InvitationAccess struct {
	Whole  bool
	Grants []domain.InvitationGrant
}

// WholeWorkspace is the access an invitation had before it could be chosen.
func WholeWorkspace() InvitationAccess { return InvitationAccess{Whole: true} }

var errNoFolders = errors.New("identity: shared folders are not wired")

func (s *Service) workspaceOf(ctx context.Context, q db.Querier, id string) (scope.Workspace, error) {
	w, ok, err := s.d.Store.GetWorkspace(ctx, q, id)
	if err != nil {
		return scope.Workspace{}, err
	}
	if !ok {
		return scope.Workspace{}, domain.ErrWorkspaceNotFound
	}
	return scope.NewWorkspace(w.ID, w.Slug)
}

// checkAccess refuses an invitation's access that cannot be kept: selected
// access with no folder, a role other than viewer or editor, a folder named
// twice or outside the workspace, or one the inviter may not manage.
func (s *Service) checkAccess(ctx context.Context, c authn.Caller, a InvitationAccess) error {
	if !a.Whole && len(a.Grants) == 0 {
		return domain.ErrSelectedNeedsFolder
	}
	if len(a.Grants) == 0 {
		return nil
	}
	if s.d.Folders == nil || s.d.Reader == nil {
		return errNoFolders
	}
	ids := make([]string, 0, len(a.Grants))
	for i, g := range a.Grants {
		if g.Role != domain.RoleViewer && g.Role != domain.RoleEditor {
			return domain.ErrFolderRole
		}
		id, err := uuid.Parse(g.ProjectID)
		if err != nil {
			return domain.ErrFolderNotFound
		}
		a.Grants[i].ProjectID = id.String()
		if slices.Contains(ids, id.String()) {
			return domain.ErrFolderRepeated
		}
		ids = append(ids, id.String())
	}
	named, err := s.d.Folders.Named(ctx, c.Workspace, ids)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, ok := named[id]; !ok {
			return domain.ErrFolderNotFound
		}
		ok, err := s.d.Reader.Check(ctx, c.GraphSubject(), authz.CanManage, authz.TypeProject, id)
		if err != nil {
			return s.listDown(ctx, err)
		}
		if !ok {
			return domain.ErrCannotShare
		}
	}
	return nil
}

// shareFolders gives an admitted person what the invitation shared. A folder
// gone since the invitation was made is skipped, and logged.
func (s *Service) shareFolders(ctx context.Context, q db.Querier, inv domain.Invitation, userID string) error {
	if len(inv.Grants) == 0 {
		return nil
	}
	if s.d.Folders == nil || s.d.Reader == nil {
		return errNoFolders
	}
	ws, err := s.workspaceOf(ctx, q, inv.WorkspaceID)
	if err != nil {
		return err
	}
	ids := make([]string, len(inv.Grants))
	for i, g := range inv.Grants {
		ids[i] = g.ProjectID
	}
	named, err := s.d.Folders.Named(ctx, ws, ids)
	if err != nil {
		return err
	}
	rw := graphRW{s.d.Reader, s.d.Graph}
	for _, g := range inv.Grants {
		if _, ok := named[g.ProjectID]; !ok {
			s.log.WarnContext(ctx, "A folder an invitation shared is gone; skipped", "invitation_id", inv.ID, "project_id", g.ProjectID, "workspace_id", inv.WorkspaceID)
			continue
		}
		if err := authz.SetFolderRole(ctx, rw, g.ProjectID, authz.UserSubject(userID), g.Role); err != nil {
			return s.graphDown(ctx, err)
		}
	}
	return nil
}

// graphRW reads and writes the graph the service holds as two ports.
type graphRW struct {
	authz.Reader
	authz.Writer
}

func (s *Service) rw() (authz.ReadWriter, error) {
	if s.d.Reader == nil {
		return nil, fmt.Errorf("%w: no graph reader", domain.ErrMembershipGraphDown)
	}
	return graphRW{s.d.Reader, s.d.Graph}, nil
}

// memberAccess is each member's access: everyone the root project has a
// reader tuple for, and the owner, reads every folder; the rest, only theirs.
func (s *Service) memberAccess(ctx context.Context, workspaceID string) (map[string]bool, error) {
	tuples, err := s.d.Reader.Read(ctx, authz.Query{Type: authz.TypeProject, ID: authz.RootProjectID(workspaceID), Relation: authz.RelReader})
	if err != nil {
		return nil, s.listDown(ctx, err)
	}
	readers := make(map[string]bool, len(tuples))
	for _, t := range tuples {
		if id, ok := cutUser(t.User); ok {
			readers[id] = true
		}
	}
	return readers, nil
}

func cutUser(subject string) (string, bool) {
	id, ok := strings.CutPrefix(subject, authz.TypeUser+":")
	return id, ok && id != "*"
}
