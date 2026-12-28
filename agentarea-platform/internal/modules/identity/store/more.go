package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/domain"
)

func workspace(id, slug, name, owner string, logo pgtype.Text, archived pgtype.Timestamptz) domain.Workspace {
	return domain.Workspace{ID: id, Slug: slug, Name: name, OwnerUserID: owner, LogoKey: textPtr(logo), ArchivedAt: zonedPtr(archived)}
}

// GetWorkspace reads a workspace by id.
func (Store) GetWorkspace(ctx context.Context, q db.Querier, id string) (domain.Workspace, bool, error) {
	r, err := New(q).GetWorkspace(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Workspace{}, false, nil
	}
	if err != nil {
		return domain.Workspace{}, false, err
	}
	return workspace(r.ID, r.Slug, r.Name, r.OwnerUserID, r.LogoKey, r.ArchivedAt), true, nil
}

// WorkspaceByRef reads the workspace whose id or slug is ref; an id wins.
func (Store) WorkspaceByRef(ctx context.Context, q db.Querier, ref string) (domain.Workspace, bool, error) {
	r, err := New(q).WorkspaceByRef(ctx, ref)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Workspace{}, false, nil
	}
	if err != nil {
		return domain.Workspace{}, false, err
	}
	return workspace(r.ID, r.Slug, r.Name, r.OwnerUserID, r.LogoKey, r.ArchivedAt), true, nil
}

// SetArchived archives the session's workspace at at, or restores it when at is nil. It returns
// the workspace as it is now and whether this call changed it.
func (st Store) SetArchived(ctx context.Context, s db.Session, at *time.Time, by string, now time.Time) (domain.Workspace, bool, error) {
	p := SetWorkspaceArchivedParams{ID: s.Workspace().ID(), Now: naive(now)}
	if at != nil {
		p.ArchivedAt = pgtype.Timestamptz{Time: *at, Valid: true}
		p.ArchivedBy = pgtype.Text{String: by, Valid: true}
	}
	n, err := New(s.Q()).SetWorkspaceArchived(ctx, p)
	if err != nil {
		return domain.Workspace{}, false, err
	}
	w, ok, err := st.GetWorkspace(ctx, s.Q(), s.Workspace().ID())
	if err == nil && !ok {
		err = domain.ErrWorkspaceNotFound
	}
	return w, n > 0, err
}

// ListWorkspacesForUser is the workspaces userID owns or is a member of,
// archived ones included, oldest first.
func (Store) ListWorkspacesForUser(ctx context.Context, q db.Querier, userID string, memberIDs []string) ([]domain.Workspace, error) {
	if memberIDs == nil {
		memberIDs = []string{}
	}
	rows, err := New(q).ListWorkspacesForUser(ctx, ListWorkspacesForUserParams{UserID: userID, MemberIds: memberIDs})
	if err != nil {
		return nil, err
	}
	out := make([]domain.Workspace, 0, len(rows))
	for _, r := range rows {
		out = append(out, workspace(r.ID, r.Slug, r.Name, r.OwnerUserID, r.LogoKey, r.ArchivedAt))
	}
	return out, nil
}

// SetLogoKey sets or clears the workspace's logo key.
func (Store) SetLogoKey(ctx context.Context, q db.Querier, id string, key *string, now time.Time) error {
	return New(q).SetWorkspaceLogo(ctx, SetWorkspaceLogoParams{LogoKey: text(key), Now: naive(now), ID: id})
}

// ListPendingInvitations is the session workspace's pending invitations, newest first.
func (Store) ListPendingInvitations(ctx context.Context, s db.Session) ([]domain.Invitation, error) {
	rows, err := New(s.Q()).ListPendingInvitations(ctx, s.Workspace().ID())
	if err != nil {
		return nil, err
	}
	out := make([]domain.Invitation, 0, len(rows))
	for _, r := range rows {
		inv, err := invitation(r.ID, r.CreatedAt, r.WorkspaceID, r.Email, r.InvitedBy, r.Status, r.ExpiresAt, r.AcceptedAt, r.AcceptedByUserID, r.MembershipGrantedAt, r.Grants, r.WholeWorkspace)
		if err != nil {
			return nil, err
		}
		out = append(out, inv)
	}
	return out, nil
}

// InvitationByID reads an invitation of any workspace.
func (Store) InvitationByID(ctx context.Context, q db.Querier, id uuid.UUID) (domain.Invitation, bool, error) {
	r, err := New(q).GetInvitation(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Invitation{}, false, nil
	}
	if err != nil {
		return domain.Invitation{}, false, err
	}
	inv, err := invitation(r.ID, r.CreatedAt, r.WorkspaceID, r.Email, r.InvitedBy, r.Status, r.ExpiresAt, r.AcceptedAt, r.AcceptedByUserID, r.MembershipGrantedAt, r.Grants, r.WholeWorkspace)
	return inv, err == nil, err
}

// RevokeInvitation marks one of the session workspace's invitations revoked.
func (Store) RevokeInvitation(ctx context.Context, s db.Session, id uuid.UUID, now time.Time) error {
	return New(s.Q()).RevokeInvitation(ctx, RevokeInvitationParams{Now: naive(now), ID: id, WorkspaceID: s.Workspace().ID()})
}

// ListMemberships is the workspace's membership rows, oldest first.
func (Store) ListMemberships(ctx context.Context, q db.Querier, workspaceID string) ([]domain.MembershipRow, error) {
	rows, err := New(q).ListMemberships(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	out := make([]domain.MembershipRow, 0, len(rows))
	for _, r := range rows {
		m := domain.MembershipRow{UserID: r.UserID, CreatedAt: r.CreatedAt.Time}
		if r.InvitationID.Valid {
			id := r.InvitationID.UUID.String()
			m.InvitationID = &id
		}
		out = append(out, m)
	}
	return out, nil
}

// MembershipUserIDs are the users with a membership row in the workspace.
func (Store) MembershipUserIDs(ctx context.Context, q db.Querier, workspaceID string) ([]string, error) {
	return New(q).MembershipUserIDs(ctx, workspaceID)
}

// KnownUserIDs are those of ids with a membership row, a recorded removal, or an
// invitation of the workspace they sent or accepted.
func (Store) KnownUserIDs(ctx context.Context, q db.Querier, workspaceID string, ids []string) ([]string, error) {
	return New(q).KnownUserIDs(ctx, KnownUserIDsParams{WorkspaceID: workspaceID, Ids: ids})
}

// AddMembership writes a membership row with no invitation.
func (Store) AddMembership(ctx context.Context, q db.Querier, workspaceID, userID string, now time.Time) error {
	return New(q).InsertMembership(ctx, InsertMembershipParams{ID: uuid.New(), Now: naive(now), WorkspaceID: workspaceID, UserID: userID})
}

// EndMembership is the SQL of WorkspaceMembershipRepository.end on the
// session's transaction: the row goes, the invitations that could bring the
// user back are revoked (the one they joined through, and every pending one
// addressed to emails or to an address they joined through, compared by
// address), and their API keys in the workspace are deactivated.
func (Store) EndMembership(ctx context.Context, s db.Session, userID string, emails []string, address func(string) string, now time.Time) error {
	qs := New(s.Q())
	ws := s.Workspace().ID()
	if err := qs.DeleteMembership(ctx, DeleteMembershipParams{WorkspaceID: ws, UserID: userID}); err != nil {
		return err
	}
	joined, err := qs.EmailsJoinedThrough(ctx, EmailsJoinedThroughParams{WorkspaceID: ws, UserID: pgtype.Text{String: userID, Valid: true}})
	if err != nil {
		return err
	}
	addresses := map[string]bool{}
	for _, e := range append(append([]string{}, emails...), joined...) {
		if e != "" {
			addresses[address(e)] = true
		}
	}
	pending, err := qs.PendingAddressedInvitations(ctx, ws)
	if err != nil {
		return err
	}
	for _, p := range pending {
		if addresses[address(p.Email)] {
			if err := qs.RevokeInvitation(ctx, RevokeInvitationParams{Now: naive(now), ID: p.ID, WorkspaceID: ws}); err != nil {
				return err
			}
		}
	}
	if err := qs.RevokeInvitationsAcceptedBy(ctx, RevokeInvitationsAcceptedByParams{Now: naive(now), WorkspaceID: ws, UserID: pgtype.Text{String: userID, Valid: true}}); err != nil {
		return err
	}
	return qs.DeactivateUserAPIKeys(ctx, DeactivateUserAPIKeysParams{Now: naive(now), WorkspaceID: ws, CreatedBy: userID})
}

func apiKey(id uuid.UUID, name, prefix string, active bool, expires pgtype.Timestamp, count int32, last, created pgtype.Timestamp, agent uuid.NullUUID, createdBy string, modelsOnly bool) domain.APIKey {
	k := domain.APIKey{
		ID: id.String(), Name: name, TokenPrefix: prefix, IsActive: active, ExpiresAt: timePtr(expires),
		AccessCount: int(count), LastAccessedAt: timePtr(last), CreatedAt: created.Time, CreatedBy: createdBy, ModelsOnly: modelsOnly,
	}
	if agent.Valid {
		a := agent.UUID.String()
		k.AgentID = &a
	}
	return k
}

// APIKeyByID reads one of the session workspace's keys, of any flavour.
func (Store) APIKeyByID(ctx context.Context, s db.Session, id uuid.UUID) (domain.APIKey, bool, error) {
	r, err := New(s.Q()).GetAPIKey(ctx, GetAPIKeyParams{WorkspaceID: s.Workspace().ID(), ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.APIKey{}, false, nil
	}
	if err != nil {
		return domain.APIKey{}, false, err
	}
	return apiKey(r.ID, r.Name, r.TokenPrefix, r.IsActive, r.ExpiresAt, r.AccessCount, r.LastAccessedAt, r.CreatedAt, r.AgentID, r.CreatedBy, r.ModelsOnly), true, nil
}

// ListAPIKeys is the session workspace's keys of every flavour, newest
// first, narrowed to a creator and an agent when given.
func (Store) ListAPIKeys(ctx context.Context, s db.Session, createdBy *string, agentID *uuid.UUID) ([]domain.APIKey, error) {
	p := ListAPIKeysParams{WorkspaceID: s.Workspace().ID(), CreatedBy: text(createdBy)}
	if agentID != nil {
		p.AgentID = uuid.NullUUID{UUID: *agentID, Valid: true}
	}
	rows, err := New(s.Q()).ListAPIKeys(ctx, p)
	if err != nil {
		return nil, err
	}
	out := make([]domain.APIKey, 0, len(rows))
	for _, r := range rows {
		out = append(out, apiKey(r.ID, r.Name, r.TokenPrefix, r.IsActive, r.ExpiresAt, r.AccessCount, r.LastAccessedAt, r.CreatedAt, r.AgentID, r.CreatedBy, r.ModelsOnly))
	}
	return out, nil
}

// DeactivateAPIKey revokes one of the session workspace's keys; the row stays.
func (Store) DeactivateAPIKey(ctx context.Context, s db.Session, id uuid.UUID, now time.Time) error {
	return New(s.Q()).DeactivateAPIKey(ctx, DeactivateAPIKeyParams{Now: naive(now), WorkspaceID: s.Workspace().ID(), ID: id})
}

// ListExternalIdentities is the user's live links, oldest first.
func (Store) ListExternalIdentities(ctx context.Context, q db.Querier, userID string) ([]domain.ExternalIdentity, error) {
	rows, err := New(q).ListExternalIdentities(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]domain.ExternalIdentity, 0, len(rows))
	for _, r := range rows {
		out = append(out, externalIdentity(r.ID, r.Provider, r.ExternalID, r.Username, r.DisplayName, r.CreatedAt))
	}
	return out, nil
}

func externalIdentity(id uuid.UUID, provider, externalID string, username, name pgtype.Text, created pgtype.Timestamp) domain.ExternalIdentity {
	return domain.ExternalIdentity{ID: id.String(), Provider: provider, ExternalID: externalID,
		Username: textPtr(username), DisplayName: textPtr(name), CreatedAt: created.Time}
}

// nonEmpty is s as a nullable column: NULL when "".
func nonEmpty(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }

// RevokeExternalIdentity unlinks one of the user's live links; false when it
// is not theirs or not live.
func (Store) RevokeExternalIdentity(ctx context.Context, q db.Querier, userID string, id uuid.UUID, now time.Time) (bool, error) {
	n, err := New(q).RevokeExternalIdentity(ctx, RevokeExternalIdentityParams{Now: naive(now), ID: id, UserID: userID})
	return n > 0, err
}

// ExternalIdentityHolder is the user a live account is linked to.
func (Store) ExternalIdentityHolder(ctx context.Context, q db.Querier, provider, externalID string) (string, bool, error) {
	u, err := New(q).ExternalIdentityHolder(ctx, ExternalIdentityHolderParams{Provider: provider, ExternalID: externalID})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	return u, err == nil, err
}

// LinkedExternalIDs are the external ids of the user's live accounts of provider, the most
// recently linked first.
func (Store) LinkedExternalIDs(ctx context.Context, q db.Querier, userID, provider string) ([]string, error) {
	ids, err := New(q).LinkedExternalIDs(ctx, LinkedExternalIDsParams{UserID: userID, Provider: provider})
	if ids == nil {
		ids = []string{}
	}
	return ids, err
}

// InsertExternalIdentity links an account to a user.
func (Store) InsertExternalIdentity(ctx context.Context, q db.Querier, userID string, a domain.MessengerAccount, method string, now time.Time) (domain.ExternalIdentity, error) {
	r, err := New(q).InsertExternalIdentity(ctx, InsertExternalIdentityParams{
		ID: uuid.New(), Now: naive(now), UserID: userID, Provider: a.Provider, ExternalID: a.ExternalID, Method: method,
		Username: nonEmpty(a.Username), DisplayName: nonEmpty(a.Name),
	})
	if err != nil {
		return domain.ExternalIdentity{}, err
	}
	return externalIdentity(r.ID, r.Provider, r.ExternalID, r.Username, r.DisplayName, r.CreatedAt), nil
}

// RenameExternalIdentity keeps how the messenger names an account the user
// already holds; a name it did not show is left as it was.
func (Store) RenameExternalIdentity(ctx context.Context, q db.Querier, userID string, a domain.MessengerAccount, now time.Time) (domain.ExternalIdentity, error) {
	r, err := New(q).RenameExternalIdentity(ctx, RenameExternalIdentityParams{
		Username: nonEmpty(a.Username), DisplayName: nonEmpty(a.Name), Now: naive(now),
		UserID: userID, Provider: a.Provider, ExternalID: a.ExternalID,
	})
	if err != nil {
		return domain.ExternalIdentity{}, err
	}
	return externalIdentity(r.ID, r.Provider, r.ExternalID, r.Username, r.DisplayName, r.CreatedAt), nil
}

// SetInvitationGrants replaces the folders one of the session workspace's invitations shares.
func (Store) SetInvitationGrants(ctx context.Context, s db.Session, id uuid.UUID, grants []domain.InvitationGrant, now time.Time) error {
	if grants == nil {
		grants = []domain.InvitationGrant{}
	}
	raw, err := json.Marshal(grants)
	if err != nil {
		return err
	}
	return New(s.Q()).SetInvitationGrants(ctx, SetInvitationGrantsParams{Grants: raw, Now: naive(now), ID: id, WorkspaceID: s.Workspace().ID()})
}

// PendingInvitationsSharing is the session workspace's pending invitations that share a folder, newest first.
func (Store) PendingInvitationsSharing(ctx context.Context, s db.Session) ([]domain.Invitation, error) {
	rows, err := New(s.Q()).PendingInvitationsWithGrants(ctx, s.Workspace().ID())
	if err != nil {
		return nil, err
	}
	out := make([]domain.Invitation, 0, len(rows))
	for _, r := range rows {
		inv, err := invitation(r.ID, r.CreatedAt, r.WorkspaceID, r.Email, r.InvitedBy, r.Status, r.ExpiresAt, r.AcceptedAt, r.AcceptedByUserID, r.MembershipGrantedAt, r.Grants, r.WholeWorkspace)
		if err != nil {
			return nil, err
		}
		out = append(out, inv)
	}
	return out, nil
}

// DeactivateEveryAPIKeyOf turns off the keys userID made in every workspace,
// and says how many were on.
func (Store) DeactivateEveryAPIKeyOf(ctx context.Context, q db.Querier, userID string, now time.Time) (int64, error) {
	return New(q).DeactivateEveryAPIKeyOf(ctx, DeactivateEveryAPIKeyOfParams{Now: naive(now), CreatedBy: userID})
}

// RecordBlock keeps the first reason of a person blocked twice.
func (Store) RecordBlock(ctx context.Context, q db.Querier, userID, reason string, now time.Time) error {
	return New(q).InsertBlockedUser(ctx, InsertBlockedUserParams{UserID: userID, Reason: reason, Now: naive(now)})
}

// DropBlock reports whether userID was blocked.
func (Store) DropBlock(ctx context.Context, q db.Querier, userID string) (bool, error) {
	n, err := New(q).DeleteBlockedUser(ctx, userID)
	return n > 0, err
}

// WorkspaceIDsOf is every workspace userID owns or is a member of.
func (Store) WorkspaceIDsOf(ctx context.Context, q db.Querier, userID string) ([]string, error) {
	return New(q).WorkspaceIDsOf(ctx, userID)
}
