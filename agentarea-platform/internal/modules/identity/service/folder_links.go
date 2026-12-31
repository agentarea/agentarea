package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/domain"
)

// FolderLinkSettings is what a folder's link gives: a folder role (viewer or
// editor), an app role ("" for none), and the email domain it is limited to.
type FolderLinkSettings struct {
	Role        string
	AppRole     string
	EmailDomain *string
}

// FolderLinkView is a link with the names someone joining it is shown.
type FolderLinkView struct {
	Link          domain.FolderLink
	MCPURL        string
	WorkspaceSlug string
	WorkspaceName string
	FolderName    string
}

// FolderLinkPath is where a link's MCP address lives under the API.
const FolderLinkPath = "/mcp/s/"

func (s *Service) folderLinkView(l domain.FolderLink, w domain.Workspace, folder string) FolderLinkView {
	return FolderLinkView{
		Link: l, MCPURL: strings.TrimRight(s.d.APIURL, "/") + FolderLinkPath + l.Token,
		WorkspaceSlug: w.Slug, WorkspaceName: w.Name, FolderName: folder,
	}
}

func normalDomain(d *string) (*string, error) {
	if d == nil {
		return nil, nil
	}
	v := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(*d), "@"))
	if v == "" {
		return nil, nil
	}
	if strings.ContainsAny(v, "@ /") || !strings.Contains(v, ".") {
		return nil, domain.ErrFolderLinkDomain
	}
	return &v, nil
}

// FolderLink is the folder's link that still admits, nil when it has none;
// the caller manages the folder.
func (s *Service) FolderLink(ctx context.Context, c authn.Caller, projectID string) (*FolderLinkView, error) {
	folder, err := s.manageFolder(ctx, c, projectID)
	if err != nil {
		return nil, err
	}
	sess, release, err := s.d.DB.Read(ctx, c.Workspace)
	if err != nil {
		return nil, err
	}
	l, ok, err := s.d.Store.AdmittingFolderLink(ctx, sess, uuid.MustParse(folder.ID))
	release()
	if err != nil || !ok {
		return nil, err
	}
	v := s.folderLinkView(l, domain.Workspace{Slug: c.Workspace.Slug()}, folder.Name)
	return &v, nil
}

// SetFolderLink turns the folder's link on with these settings, or changes
// the settings of the one that admits; reset turns that one off first, so the
// link gets a new address.
func (s *Service) SetFolderLink(ctx context.Context, c authn.Caller, projectID string, set FolderLinkSettings, reset bool) (FolderLinkView, error) {
	folder, err := s.manageFolder(ctx, c, projectID)
	if err != nil {
		return FolderLinkView{}, err
	}
	if set.Role != domain.RoleViewer && set.Role != domain.RoleEditor {
		return FolderLinkView{}, domain.ErrFolderLinkRole
	}
	if !validAppRole(&set.AppRole) {
		return FolderLinkView{}, domain.ErrAppRole
	}
	emailDomain, err := normalDomain(set.EmailDomain)
	if err != nil {
		return FolderLinkView{}, err
	}
	project := uuid.MustParse(folder.ID)
	var out domain.FolderLink
	err = s.d.DB.Write(ctx, c.Workspace, func(ctx context.Context, sess db.Session) error {
		if reset {
			if _, err := s.d.Store.RevokeFolderLink(ctx, sess, project, s.utc()); err != nil {
				return err
			}
		}
		l, ok, err := s.d.Store.AdmittingFolderLink(ctx, sess, project)
		if err != nil {
			return err
		}
		if ok {
			l.Role, l.AppRole, l.EmailDomain = set.Role, set.AppRole, emailDomain
			out, _, err = s.d.Store.UpdateFolderLink(ctx, sess, l)
			return err
		}
		raw := make([]byte, TokenBytes)
		if _, err := rand.Read(raw); err != nil {
			return err
		}
		out, err = s.d.Store.InsertFolderLink(ctx, sess, domain.FolderLink{
			ProjectID: folder.ID, Token: base64.RawURLEncoding.EncodeToString(raw), Role: set.Role, AppRole: set.AppRole,
			EmailDomain: emailDomain, CreatedBy: c.UserID,
		}, s.utc())
		return err
	})
	if err != nil {
		return FolderLinkView{}, err
	}
	meta := map[string]any{"resource_name": folder.Name, "role": set.Role, "app_role": set.AppRole, "reset": reset}
	if emailDomain != nil {
		meta["email_domain"] = *emailDomain
	}
	if err := s.audit(ctx, c, "access.link", "project", folder.ID, meta); err != nil {
		return FolderLinkView{}, err
	}
	return s.folderLinkView(out, domain.Workspace{Slug: c.Workspace.Slug()}, folder.Name), nil
}

// RevokeFolderLink turns the folder's link off: nobody joins by it again,
// and who joined keeps their roles.
func (s *Service) RevokeFolderLink(ctx context.Context, c authn.Caller, projectID string) error {
	folder, err := s.manageFolder(ctx, c, projectID)
	if err != nil {
		return err
	}
	var revoked bool
	err = s.d.DB.Write(ctx, c.Workspace, func(ctx context.Context, sess db.Session) error {
		var err error
		revoked, err = s.d.Store.RevokeFolderLink(ctx, sess, uuid.MustParse(folder.ID), s.utc())
		return err
	})
	if err != nil {
		return err
	}
	if !revoked {
		return domain.ErrFolderLinkNotFound
	}
	return s.audit(ctx, c, "access.link.revoke", "project", folder.ID, map[string]any{"resource_name": folder.Name})
}

// linkByToken is the link a token names, and its workspace; admitting asks
// for a link that still admits.
func (s *Service) linkByToken(ctx context.Context, token string, admitting bool) (domain.FolderLink, domain.Workspace, error) {
	q, release, err := s.d.DB.Global().Read(ctx)
	if err != nil {
		return domain.FolderLink{}, domain.Workspace{}, err
	}
	defer release()
	l, ok, err := s.d.Store.FolderLinkByToken(ctx, q, token)
	if err != nil {
		return domain.FolderLink{}, domain.Workspace{}, err
	}
	if !ok || (admitting && l.RevokedAt != nil) {
		return domain.FolderLink{}, domain.Workspace{}, domain.ErrFolderLinkNotFound
	}
	w, ok, err := s.d.Store.GetWorkspace(ctx, q, l.WorkspaceID)
	if err != nil {
		return domain.FolderLink{}, domain.Workspace{}, err
	}
	if !ok || w.ArchivedAt != nil {
		return domain.FolderLink{}, domain.Workspace{}, domain.ErrFolderLinkNotFound
	}
	return l, w, nil
}

// PreviewFolderLink is what joining the link gives, for a signed-in person
// to see before they join.
func (s *Service) PreviewFolderLink(ctx context.Context, token string) (FolderLinkView, error) {
	l, w, err := s.linkByToken(ctx, token, true)
	if err != nil {
		return FolderLinkView{}, err
	}
	folders, err := s.folders()
	if err != nil {
		return FolderLinkView{}, err
	}
	ws, err := scope.NewWorkspace(w.ID, w.Slug)
	if err != nil {
		return FolderLinkView{}, err
	}
	named, err := folders.Named(ctx, ws, []string{l.ProjectID})
	if err != nil {
		return FolderLinkView{}, err
	}
	folder, ok := named[l.ProjectID]
	if !ok {
		return FolderLinkView{}, domain.ErrFolderLinkNotFound
	}
	return s.folderLinkView(l, w, folder.Name), nil
}

// JoinFolderLink gives the signed-in user the link's roles on its folder,
// joining them to the workspace when they are not in it. Someone who already
// opens the folder keeps the roles they have. A link limited to a domain
// admits only an address there that the user verified.
func (s *Service) JoinFolderLink(ctx context.Context, p authn.Principal, token string) (FolderLinkView, error) {
	if p.Credential == nil || p.Credential.Kind != authn.KindSession {
		return FolderLinkView{}, domain.ErrFolderLinkSession
	}
	v, err := s.PreviewFolderLink(ctx, token)
	if err != nil {
		return FolderLinkView{}, err
	}
	l := v.Link
	if l.EmailDomain != nil {
		if err := s.verifiedAt(ctx, p.UserID, *l.EmailDomain); err != nil {
			return FolderLinkView{}, err
		}
	}
	rw, err := s.rw()
	if err != nil {
		return FolderLinkView{}, err
	}
	subject := authz.UserSubject(p.UserID)
	opens, err := s.d.Reader.Check(ctx, subject, authz.CanRead, authz.TypeProject, l.ProjectID)
	if err != nil {
		return FolderLinkView{}, s.listDown(ctx, err)
	}
	if opens {
		return v, nil
	}
	member, err := authz.IsWorkspaceMember(ctx, s.d.Reader, l.WorkspaceID, p.UserID)
	if err != nil {
		return FolderLinkView{}, s.listDown(ctx, err)
	}
	if !member {
		if err := s.joinByLink(ctx, p, l); err != nil {
			return FolderLinkView{}, err
		}
	}
	if err := authz.SetFolderGrant(ctx, rw, l.ProjectID, subject, authz.FolderGrant{Folder: l.Role, Apps: l.AppRole}); err != nil {
		return FolderLinkView{}, s.graphDown(ctx, err)
	}
	s.log.InfoContext(ctx, "A user joined a folder by its link", "user_id", p.UserID, "workspace_id", l.WorkspaceID, "project_id", l.ProjectID, "link_id", l.ID)
	return v, nil
}

// joinByLink admits the user to the link's workspace through an invitation
// the link writes and they accept at once, so the membership row, the graph
// and undoing a failed grant are the invitation's.
func (s *Service) joinByLink(ctx context.Context, p authn.Principal, l domain.FolderLink) error {
	q, release, err := s.d.DB.Global().Read(ctx)
	if err != nil {
		return err
	}
	ws, err := s.workspaceOf(ctx, q, l.WorkspaceID)
	release()
	if err != nil {
		return err
	}
	raw := make([]byte, TokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return err
	}
	var email *string
	if p.Email != "" {
		email = &p.Email
	}
	at := s.utc()
	var inv domain.Invitation
	err = s.d.DB.Write(ctx, ws, func(ctx context.Context, sess db.Session) error {
		var err error
		inv, err = s.d.Store.InsertInvitation(ctx, sess, uuid.New(), email, hashToken(base64.RawURLEncoding.EncodeToString(raw)), l.CreatedBy,
			at.Add(time.Hour), s.local(), false, []domain.InvitationGrant{{ProjectID: l.ProjectID, Role: l.Role}})
		if err != nil {
			return err
		}
		return s.d.Store.MarkAccepted(ctx, sess.Q(), uuid.MustParse(inv.ID), p.UserID, at, s.local())
	})
	if err != nil {
		return err
	}
	inv.Status, inv.AcceptedAt, inv.AcceptedByUserID = domain.StatusAccepted, &at, &p.UserID
	return s.admit(ctx, inv, p.UserID)
}

// verifiedAt refuses a user without a verified address at emailDomain.
func (s *Service) verifiedAt(ctx context.Context, userID, emailDomain string) error {
	if s.d.Directory == nil {
		return domain.ErrFolderLinkDomain
	}
	who, err := s.d.Directory.Lookup(ctx, userID)
	if err != nil {
		return err
	}
	if who == nil || !slices.ContainsFunc(who.VerifiedEmails, func(e string) bool {
		return strings.HasSuffix(strings.ToLower(strings.TrimSpace(e)), "@"+emailDomain)
	}) {
		return domain.ErrFolderLinkDomain
	}
	return nil
}

// FolderLinks is api.FolderLinks over the service.
type FolderLinks struct{ S *Service }

var _ api.FolderLinks = FolderLinks{}

// LinkWorkspace is the workspace a link's token names, turned off or not:
// who joined by it keeps reaching the workspace at its address.
func (f FolderLinks) LinkWorkspace(ctx context.Context, token string) (string, error) {
	l, _, err := f.S.linkByToken(ctx, token, false)
	if errors.Is(err, domain.ErrFolderLinkNotFound) {
		return "", api.ErrFolderLinkNotFound
	}
	return l.WorkspaceID, err
}
