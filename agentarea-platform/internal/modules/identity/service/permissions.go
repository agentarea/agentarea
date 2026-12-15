package service

import (
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/domain"
	projectsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/projects/api"
)

// Who a permission shows, and what state it is in.
const (
	PermissionActive  = "active"
	PermissionPending = "pending"

	permissionUser       = "u_"
	permissionInvitation = "i_"
)

// PermissionSubject is the person a permission names; Name and Email are nil
// when the identity directory does not know them.
type PermissionSubject struct {
	ID      string
	Name    *string
	Email   *string
	Picture *string
}

// InheritedFrom is where an inherited permission comes from: a folder above
// this one, or the workspace itself.
type InheritedFrom struct {
	Type string
	ID   string
	Name string
}

// Permission is one person's roles on a folder: the folder role, and the app
// role ("" for none) over the connections shared into it. The kinds of object
// that share access later add their own mounts and roles; this is the folder's.
type Permission struct {
	ID            string
	Type          string
	Subject       PermissionSubject
	Role          string
	AppRole       string
	Inherited     bool
	InheritedFrom *InheritedFrom
	Status        string
}

func (s *Service) folders() (projectsapi.Folders, error) {
	if s.d.Folders == nil || s.d.Reader == nil {
		return nil, errNoFolders
	}
	return s.d.Folders, nil
}

// manageFolder admits the caller to change who reaches the folder: a folder
// that is not the workspace's, or that the caller cannot read, is not found;
// one it reads but does not manage is refused.
func (s *Service) manageFolder(ctx context.Context, c authn.Caller, projectID string) (projectsapi.Folder, error) {
	folders, err := s.folders()
	if err != nil {
		return projectsapi.Folder{}, err
	}
	id, err := uuid.Parse(projectID)
	if err != nil {
		return projectsapi.Folder{}, domain.ErrFolderNotFound
	}
	named, err := folders.Named(ctx, c.Workspace, []string{id.String()})
	if err != nil {
		return projectsapi.Folder{}, err
	}
	folder, ok := named[id.String()]
	if !ok {
		return projectsapi.Folder{}, domain.ErrFolderNotFound
	}
	subject := c.GraphSubject()
	can, err := s.d.Reader.Check(ctx, subject, authz.CanManage, authz.TypeProject, folder.ID)
	if err != nil {
		return projectsapi.Folder{}, s.listDown(ctx, err)
	}
	if can {
		return folder, nil
	}
	readable, err := s.d.Reader.Check(ctx, subject, authz.CanRead, authz.TypeProject, folder.ID)
	if err != nil {
		return projectsapi.Folder{}, s.listDown(ctx, err)
	}
	if !readable {
		return projectsapi.Folder{}, domain.ErrFolderNotFound
	}
	return projectsapi.Folder{}, domain.ErrCannotShare
}

func (s *Service) person(known map[string]domain.Identity, userID string) PermissionSubject {
	out := PermissionSubject{ID: userID}
	if rec, ok := known[userID]; ok {
		out.Name, out.Email, out.Picture = rec.DisplayName, rec.Email, rec.Picture
	}
	return out
}

// rolesOn is the roles the people holding a folder role on the object hold on it.
func (s *Service) rolesOn(ctx context.Context, object string) (map[string]authz.FolderGrant, error) {
	_, id := authz.SplitObject(object)
	roles, err := authz.FolderRoles(ctx, s.d.Reader, id)
	if err != nil {
		return nil, s.listDown(ctx, err)
	}
	out := make(map[string]authz.FolderGrant, len(roles))
	for subject, g := range roles {
		if userID, ok := cutUser(subject); ok && g.Folder != "" {
			out[userID] = g
		}
	}
	return out, nil
}

// ListPermissions is who reaches the folder: the people it is shared with,
// those who reach it through a folder above or through the workspace (not
// editable here), and the invitations that will.
func (s *Service) ListPermissions(ctx context.Context, c authn.Caller, projectID string) ([]Permission, error) {
	folder, err := s.manageFolder(ctx, c, projectID)
	if err != nil {
		return nil, err
	}
	ancestors, err := s.d.Folders.Ancestors(ctx, c.Workspace, folder.ID)
	if err != nil {
		return nil, err
	}
	type entry struct {
		userID string
		grant  authz.FolderGrant
		from   *InheritedFrom
	}
	var entries []entry
	direct, err := s.rolesOn(ctx, authz.ObjectRef(authz.TypeProject, folder.ID))
	if err != nil {
		return nil, err
	}
	for _, userID := range sortedKeys(direct) {
		entries = append(entries, entry{userID: userID, grant: direct[userID]})
	}
	for _, a := range ancestors {
		roles, err := s.rolesOn(ctx, authz.ObjectRef(authz.TypeProject, a.ID))
		if err != nil {
			return nil, err
		}
		for _, userID := range sortedKeys(roles) {
			entries = append(entries, entry{userID: userID, grant: roles[userID], from: &InheritedFrom{Type: "folder", ID: a.ID, Name: a.Name}})
		}
	}
	root, err := s.rolesOn(ctx, authz.RootProject(c.Workspace.ID()))
	if err != nil {
		return nil, err
	}
	admins, err := s.d.Reader.Read(ctx, authz.Query{Type: authz.TypeWorkspace, ID: c.Workspace.ID(), Relation: authz.RelAdmin})
	if err != nil {
		return nil, s.listDown(ctx, err)
	}
	for _, t := range admins {
		if userID, ok := cutUser(t.User); ok {
			root[userID] = authz.FolderGrant{Folder: domain.RoleManager, Apps: root[userID].Apps}
		}
	}
	for _, userID := range sortedKeys(root) {
		entries = append(entries, entry{userID: userID, grant: root[userID], from: &InheritedFrom{Type: "workspace", ID: c.Workspace.ID()}})
	}
	pending, err := s.pendingOn(ctx, c, folder.ID)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(entries))
	for _, e := range entries {
		ids = append(ids, e.userID)
	}
	known, err := s.identities(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]Permission, 0, len(entries)+len(pending))
	for _, e := range entries {
		out = append(out, Permission{
			ID: permissionUser + e.userID, Type: "user", Subject: s.person(known, e.userID), Role: e.grant.Folder, AppRole: e.grant.Apps,
			Inherited: e.from != nil, InheritedFrom: e.from, Status: PermissionActive,
		})
	}
	return append(out, pending...), nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func (s *Service) pendingOn(ctx context.Context, c authn.Caller, folderID string) ([]Permission, error) {
	sess, release, err := s.d.DB.Read(ctx, c.Workspace)
	if err != nil {
		return nil, err
	}
	invs, err := s.d.Store.PendingInvitationsSharing(ctx, sess)
	release()
	if err != nil {
		return nil, err
	}
	var out []Permission
	for _, inv := range invs {
		for _, g := range inv.Grants {
			if g.ProjectID == folderID {
				out = append(out, Permission{
					ID: permissionInvitation + inv.ID, Type: "user", Subject: PermissionSubject{Email: inv.Email},
					Role: g.Role, Status: PermissionPending,
				})
			}
		}
	}
	return out, nil
}

// PermissionGrant is who to share a folder with: a member by id, or a person
// by email. AppRole nil keeps the app role the member holds; "" takes it.
type PermissionGrant struct {
	UserID  string
	Email   string
	Role    string
	AppRole *string
}

// GrantedPermission is the permission a grant made; Invitation is set when
// the person was not in the workspace and an invitation was made for them.
type GrantedPermission struct {
	Permission
	Invitation *CreatedInvitation
}

func validFolderRole(role string) bool {
	_, ok := authz.FolderRelations(role)
	return ok
}

func validAppRole(role *string) bool {
	if role == nil || *role == "" {
		return true
	}
	_, ok := authz.AppRelations(*role)
	return ok
}

// setRoles writes the member's folder role, and their app role when appRole
// is set, in one write; it returns the app role they hold after it. A folder
// manager may grant either app role on their folder.
func (s *Service) setRoles(ctx context.Context, folderID, userID, role string, appRole *string) (string, error) {
	rw, err := s.rw()
	if err != nil {
		return "", err
	}
	subject := authz.UserSubject(userID)
	if appRole != nil {
		return *appRole, authz.SetFolderGrant(ctx, rw, folderID, subject, authz.FolderGrant{Folder: role, Apps: *appRole})
	}
	if err := authz.SetFolderRole(ctx, rw, folderID, subject, role); err != nil {
		return "", err
	}
	roles, err := authz.FolderRoles(ctx, rw, folderID)
	if err != nil {
		return "", s.listDown(ctx, err)
	}
	return roles[subject].Apps, nil
}

func roleAudit(base map[string]any, role string, appRole *string) map[string]any {
	base["role"] = role
	if appRole != nil {
		base["app_role"] = *appRole
	}
	return base
}

// GrantPermission shares the folder: with a member at once, with someone who
// is not one by an invitation that carries the grant.
func (s *Service) GrantPermission(ctx context.Context, c authn.Caller, projectID string, g PermissionGrant) (GrantedPermission, error) {
	folder, err := s.manageFolder(ctx, c, projectID)
	if err != nil {
		return GrantedPermission{}, err
	}
	if !validFolderRole(g.Role) {
		return GrantedPermission{}, domain.ErrPermissionRole
	}
	if !validAppRole(g.AppRole) {
		return GrantedPermission{}, domain.ErrAppRole
	}
	if (g.UserID == "") == (g.Email == "") {
		return GrantedPermission{}, domain.ErrPermissionSubject
	}
	userID := g.UserID
	if g.Email != "" {
		if userID, err = s.memberByEmail(ctx, c.Workspace.ID(), g.Email); err != nil {
			return GrantedPermission{}, err
		}
	}
	if userID == "" {
		if g.Role == domain.RoleManager {
			return GrantedPermission{}, domain.ErrInvitedManager
		}
		if g.AppRole != nil && *g.AppRole != "" {
			return GrantedPermission{}, domain.ErrInvitedAppRole
		}
		email := g.Email
		inv, err := s.CreateInvitation(ctx, c, &email, nil, InvitationAccess{Grants: []domain.InvitationGrant{{ProjectID: folder.ID, Role: g.Role}}})
		if err != nil {
			return GrantedPermission{}, err
		}
		if err := s.audit(ctx, c, "access.grant", "project", folder.ID, map[string]any{"resource_name": folder.Name, "email": email, "role": g.Role, "pending": true}); err != nil {
			return GrantedPermission{}, err
		}
		return GrantedPermission{
			Permission: Permission{ID: permissionInvitation + inv.ID, Type: "user", Subject: PermissionSubject{Email: &email}, Role: g.Role, Status: PermissionPending},
			Invitation: &inv,
		}, nil
	}
	ok, err := authz.IsWorkspaceMember(ctx, s.d.Reader, c.Workspace.ID(), userID)
	if err != nil {
		return GrantedPermission{}, s.listDown(ctx, err)
	}
	if !ok {
		return GrantedPermission{}, domain.ErrNotMemberToShare
	}
	appRole, err := s.setRoles(ctx, folder.ID, userID, g.Role, g.AppRole)
	if err != nil {
		return GrantedPermission{}, err
	}
	if err := s.audit(ctx, c, "access.grant", "project", folder.ID, roleAudit(map[string]any{"resource_name": folder.Name, "user_id": userID}, g.Role, g.AppRole)); err != nil {
		return GrantedPermission{}, err
	}
	known, err := s.identities(ctx, []string{userID})
	if err != nil {
		return GrantedPermission{}, err
	}
	return GrantedPermission{Permission: Permission{
		ID: permissionUser + userID, Type: "user", Subject: s.person(known, userID), Role: g.Role, AppRole: appRole, Status: PermissionActive,
	}}, nil
}

// memberByEmail is the member whose address is email, "" when there is none.
func (s *Service) memberByEmail(ctx context.Context, workspaceID, email string) (string, error) {
	ids, err := s.memberIDs(ctx, workspaceID)
	if err != nil {
		return "", err
	}
	known, err := s.identities(ctx, ids)
	if err != nil {
		return "", err
	}
	for _, id := range ids {
		if rec, ok := known[id]; ok && rec.Email != nil && fold(*rec.Email) == fold(email) {
			return id, nil
		}
	}
	return "", nil
}

// parsePermissionID splits u_<user id> from i_<invitation id>.
func parsePermissionID(id string) (kind, rest string, ok bool) {
	for _, prefix := range []string{permissionUser, permissionInvitation} {
		if rest, found := strings.CutPrefix(id, prefix); found && rest != "" {
			return prefix, rest, true
		}
	}
	return "", "", false
}

// invitationGrant finds the pending invitation of the permission and its grant on the folder.
func (s *Service) invitationGrant(ctx context.Context, c authn.Caller, folderID, rawID string) (domain.Invitation, int, error) {
	id, err := uuid.Parse(rawID)
	if err != nil {
		return domain.Invitation{}, 0, domain.ErrPermissionNotFound
	}
	sess, release, err := s.d.DB.Read(ctx, c.Workspace)
	if err != nil {
		return domain.Invitation{}, 0, err
	}
	inv, ok, err := s.d.Store.InvitationByID(ctx, sess.Q(), id)
	release()
	if err != nil {
		return domain.Invitation{}, 0, err
	}
	if !ok || inv.WorkspaceID != c.Workspace.ID() || inv.Status != domain.StatusPending {
		return domain.Invitation{}, 0, domain.ErrPermissionNotFound
	}
	at := slices.IndexFunc(inv.Grants, func(g domain.InvitationGrant) bool { return g.ProjectID == folderID })
	if at < 0 {
		return domain.Invitation{}, 0, domain.ErrPermissionNotFound
	}
	return inv, at, nil
}

// UpdatePermission changes the roles of a permission set on this folder; a
// nil appRole keeps the app role.
func (s *Service) UpdatePermission(ctx context.Context, c authn.Caller, projectID, permissionID, role string, appRole *string) (Permission, error) {
	folder, err := s.manageFolder(ctx, c, projectID)
	if err != nil {
		return Permission{}, err
	}
	if !validFolderRole(role) {
		return Permission{}, domain.ErrPermissionRole
	}
	if !validAppRole(appRole) {
		return Permission{}, domain.ErrAppRole
	}
	kind, rest, ok := parsePermissionID(permissionID)
	if !ok {
		return Permission{}, domain.ErrPermissionNotFound
	}
	if kind == permissionInvitation {
		if role == domain.RoleManager {
			return Permission{}, domain.ErrInvitedManager
		}
		if appRole != nil && *appRole != "" {
			return Permission{}, domain.ErrInvitedAppRole
		}
		inv, at, err := s.invitationGrant(ctx, c, folder.ID, rest)
		if err != nil {
			return Permission{}, err
		}
		grants := slices.Clone(inv.Grants)
		grants[at].Role = role
		if err := s.setGrants(ctx, c, inv.ID, grants); err != nil {
			return Permission{}, err
		}
		if err := s.audit(ctx, c, "access.update", "project", folder.ID, map[string]any{"resource_name": folder.Name, "invitation_id": inv.ID, "role": role}); err != nil {
			return Permission{}, err
		}
		return Permission{ID: permissionID, Type: "user", Subject: PermissionSubject{Email: inv.Email}, Role: role, Status: PermissionPending}, nil
	}
	roles, err := s.rolesOn(ctx, authz.ObjectRef(authz.TypeProject, folder.ID))
	if err != nil {
		return Permission{}, err
	}
	if _, held := roles[rest]; !held {
		return Permission{}, domain.ErrPermissionNotFound
	}
	held, err := s.setRoles(ctx, folder.ID, rest, role, appRole)
	if err != nil {
		return Permission{}, err
	}
	if err := s.audit(ctx, c, "access.update", "project", folder.ID, roleAudit(map[string]any{"resource_name": folder.Name, "user_id": rest}, role, appRole)); err != nil {
		return Permission{}, err
	}
	known, err := s.identities(ctx, []string{rest})
	if err != nil {
		return Permission{}, err
	}
	return Permission{ID: permissionID, Type: "user", Subject: s.person(known, rest), Role: role, AppRole: held, Status: PermissionActive}, nil
}

func (s *Service) setGrants(ctx context.Context, c authn.Caller, invitationID string, grants []domain.InvitationGrant) error {
	return s.d.DB.Write(ctx, c.Workspace, func(ctx context.Context, sess db.Session) error {
		return s.d.Store.SetInvitationGrants(ctx, sess, uuid.MustParse(invitationID), grants, s.local())
	})
}

// RevokePermission takes a permission set on this folder away. An invitation
// that shared nothing else is revoked with it.
func (s *Service) RevokePermission(ctx context.Context, c authn.Caller, projectID, permissionID string) error {
	folder, err := s.manageFolder(ctx, c, projectID)
	if err != nil {
		return err
	}
	kind, rest, ok := parsePermissionID(permissionID)
	if !ok {
		return domain.ErrPermissionNotFound
	}
	if kind == permissionInvitation {
		inv, at, err := s.invitationGrant(ctx, c, folder.ID, rest)
		if err != nil {
			return err
		}
		grants := slices.Delete(slices.Clone(inv.Grants), at, at+1)
		if len(grants) == 0 && !inv.WholeWorkspace {
			if _, err := s.revokeInvitation(ctx, c, uuid.MustParse(inv.ID)); err != nil {
				return err
			}
		} else if err := s.setGrants(ctx, c, inv.ID, grants); err != nil {
			return err
		}
		return s.audit(ctx, c, "access.revoke", "project", folder.ID, map[string]any{"resource_name": folder.Name, "invitation_id": inv.ID})
	}
	roles, err := s.rolesOn(ctx, authz.ObjectRef(authz.TypeProject, folder.ID))
	if err != nil {
		return err
	}
	if _, held := roles[rest]; !held {
		return domain.ErrPermissionNotFound
	}
	rw, err := s.rw()
	if err != nil {
		return err
	}
	if err := authz.ClearFolderRole(ctx, rw, folder.ID, authz.UserSubject(rest)); err != nil {
		return err
	}
	return s.audit(ctx, c, "access.revoke", "project", folder.ID, map[string]any{"resource_name": folder.Name, "user_id": rest})
}
