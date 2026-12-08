package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/domain"
)

func folderLink(r FolderLink) domain.FolderLink {
	l := domain.FolderLink{
		ID: r.ID.String(), WorkspaceID: r.WorkspaceID, ProjectID: r.ProjectID.String(), Token: r.Token,
		Role: r.Role, EmailDomain: textPtr(r.EmailDomain), CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt.Time, RevokedAt: timePtr(r.RevokedAt),
	}
	if r.AppRole.Valid {
		l.AppRole = r.AppRole.String
	}
	return l
}

func found(r FolderLink, err error) (domain.FolderLink, bool, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.FolderLink{}, false, nil
	}
	if err != nil {
		return domain.FolderLink{}, false, err
	}
	return folderLink(r), true, nil
}

func appRole(role string) *string {
	if role == "" {
		return nil
	}
	return &role
}

// AdmittingFolderLink is the folder's link that still admits.
func (Store) AdmittingFolderLink(ctx context.Context, s db.Session, projectID uuid.UUID) (domain.FolderLink, bool, error) {
	return found(New(s.Q()).AdmittingFolderLink(ctx, AdmittingFolderLinkParams{WorkspaceID: s.Workspace().ID(), ProjectID: projectID}))
}

// FolderLinkByToken finds a link of any workspace, turned off or not.
func (Store) FolderLinkByToken(ctx context.Context, q db.Querier, token string) (domain.FolderLink, bool, error) {
	return found(New(q).FolderLinkByToken(ctx, token))
}

// InsertFolderLink adds a link to a folder of the session's workspace.
func (Store) InsertFolderLink(ctx context.Context, s db.Session, l domain.FolderLink, now time.Time) (domain.FolderLink, error) {
	project, err := uuid.Parse(l.ProjectID)
	if err != nil {
		return domain.FolderLink{}, err
	}
	r, err := New(s.Q()).InsertFolderLink(ctx, InsertFolderLinkParams{
		ID: uuid.New(), WorkspaceID: s.Workspace().ID(), ProjectID: project, Token: l.Token, Role: l.Role,
		AppRole: text(appRole(l.AppRole)), EmailDomain: text(l.EmailDomain), CreatedBy: l.CreatedBy, Now: naive(now),
	})
	return folderLink(r), err
}

// UpdateFolderLink changes the roles and domain of a link that still admits.
func (Store) UpdateFolderLink(ctx context.Context, s db.Session, l domain.FolderLink) (domain.FolderLink, bool, error) {
	id, err := uuid.Parse(l.ID)
	if err != nil {
		return domain.FolderLink{}, false, err
	}
	return found(New(s.Q()).UpdateFolderLink(ctx, UpdateFolderLinkParams{
		WorkspaceID: s.Workspace().ID(), ID: id, Role: l.Role, AppRole: text(appRole(l.AppRole)), EmailDomain: text(l.EmailDomain),
	}))
}

// RevokeFolderLink turns the folder's link off; false when none admitted.
func (Store) RevokeFolderLink(ctx context.Context, s db.Session, projectID uuid.UUID, now time.Time) (bool, error) {
	n, err := New(s.Q()).RevokeFolderLink(ctx, RevokeFolderLinkParams{WorkspaceID: s.Workspace().ID(), ProjectID: projectID, Now: naive(now)})
	return n > 0, err
}
