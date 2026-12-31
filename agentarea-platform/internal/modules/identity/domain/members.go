package domain

import (
	"cmp"
	"errors"
	"slices"
	"time"
)

// Member is WorkspaceMemberView: a graph member with what its membership row
// adds. JoinedAt is nil for members granted before rows were written.
type Member struct {
	UserID       string
	JoinedAt     *time.Time
	InvitationID *string
}

// MembershipRow is a workspace_memberships row.
type MembershipRow struct {
	UserID       string
	CreatedAt    time.Time
	InvitationID *string
}

// Members joins the graph's member ids with the rows and orders them as
// _member_order does: known join dates first, by date, then by user id.
func Members(memberIDs []string, rows []MembershipRow) []Member {
	byUser := make(map[string]MembershipRow, len(rows))
	for _, r := range rows {
		byUser[r.UserID] = r
	}
	out := make([]Member, 0, len(memberIDs))
	for _, id := range memberIDs {
		m := Member{UserID: id}
		if r, ok := byUser[id]; ok {
			at := r.CreatedAt
			m.JoinedAt, m.InvitationID = &at, r.InvitationID
		}
		out = append(out, m)
	}
	slices.SortStableFunc(out, func(a, b Member) int {
		switch {
		case a.JoinedAt == nil && b.JoinedAt != nil:
			return 1
		case a.JoinedAt != nil && b.JoinedAt == nil:
			return -1
		case a.JoinedAt != nil && !a.JoinedAt.Equal(*b.JoinedAt):
			return a.JoinedAt.Compare(*b.JoinedAt)
		}
		return cmp.Compare(a.UserID, b.UserID)
	})
	return out
}

// Identity is IdentityRecord: what the identity provider knows of a user.
type Identity struct {
	UserID      string
	Email       *string
	DisplayName *string
	// Picture is the http(s) address of the person's photo, from their
	// sign-in provider.
	Picture *string
	// VerifiedEmails are the addresses the user proved they read; only a
	// single lookup fills them.
	VerifiedEmails []string
}

// IdentityFor is identity_for: the directory's answer, and for the caller
// alone the email of their own verified token.
func IdentityFor(userID string, identities map[string]Identity, currentUserID string, currentEmail *string) Identity {
	out := Identity{UserID: userID}
	if id, ok := identities[userID]; ok {
		out.Email, out.DisplayName, out.Picture = id.Email, id.DisplayName, id.Picture
	}
	if userID == currentUserID {
		if out.Email == nil {
			out.Email = currentEmail
		}
		if out.DisplayName == nil {
			out.DisplayName = out.Email
		}
	}
	return out
}

// Membership refusals (workspaces/service.py), with the route's status.
var (
	ErrOwnerRemoval    = &Refusal{Status: 409, Detail: "The workspace owner cannot be removed; transfer ownership first."}
	ErrLastMember      = &Refusal{Status: 409, Detail: "The last member cannot leave; the workspace would be unreachable."}
	ErrRemovalOwner    = &Refusal{Status: 403, Detail: "Only the workspace owner can remove other members."}
	ErrMemberGone      = &Refusal{Status: 404, Detail: "Member not found"}
	ErrAgentMembership = &Refusal{Status: 403, Detail: "An agent cannot change who is a member of the workspace."}
	ErrRemovalWork     = &Refusal{Status: 422, Detail: "work must be keep (everything the member owns keeps running) or stop (all of it stops)"}
	ErrRemovalNoWork   = &Refusal{Status: 500, Detail: "Member removal needs what streams, connections and runs hold of the member, which is not wired"}
)

// Refusal is an HTTPException the module raises: status and detail.
type Refusal struct {
	Status int
	Detail string
}

func (e *Refusal) Error() string { return e.Detail }

// OwnershipUnavailableError is a ResourceOwnershipError that reached the app's
// handler (503 resource_ownership_unavailable).
type OwnershipUnavailableError struct{ Err error }

func (e *OwnershipUnavailableError) Error() string { return e.Err.Error() }

func (e *OwnershipUnavailableError) Unwrap() error { return e.Err }

// More refusals of the module's routes.
var (
	ErrSelectedNeedsFolder    = &Refusal{Status: 422, Detail: "Selected access needs at least one folder"}
	ErrFolderRole             = &Refusal{Status: 422, Detail: "A folder is shared as viewer or editor"}
	ErrFolderRepeated         = &Refusal{Status: 422, Detail: "A folder is named once"}
	ErrFolderNotFound         = &Refusal{Status: 404, Detail: "Folder not found"}
	ErrCannotShare            = &Refusal{Status: 403, Detail: "You cannot share this folder"}
	ErrPermissionNotFound     = &Refusal{Status: 404, Detail: "Permission not found"}
	ErrNotMemberToShare       = &Refusal{Status: 404, Detail: "That person is not a member of this workspace"}
	ErrPermissionSubject      = &Refusal{Status: 422, Detail: "A permission names a member by id or a person by email"}
	ErrPermissionRole         = &Refusal{Status: 422, Detail: "A role is viewer, editor or manager"}
	ErrInvitedManager         = &Refusal{Status: 422, Detail: "Someone not yet in the workspace is invited as viewer or editor"}
	ErrAppRole                = &Refusal{Status: 422, Detail: "An app role is apps.viewer or apps.operator"}
	ErrInvitedAppRole         = &Refusal{Status: 422, Detail: "Apps are shared with someone once they are in the workspace"}
	ErrInvitationIDNotFound   = &Refusal{Status: 404, Detail: "Invitation not found"}
	ErrInvitationWorkspace    = &Refusal{Status: 404, Detail: "invitation workspace not found"}
	ErrAPIKeyNotFound         = &Refusal{Status: 404, Detail: "API key not found"}
	ErrLinkNotFound           = &Refusal{Status: 404, Detail: "No such linked account"}
	ErrLinkingNeedsRedis      = &Refusal{Status: 503, Detail: "Account linking needs the Redis broker"}
	ErrLinkOfferGone          = &Refusal{Status: 404, Detail: "This link has expired or was already used"}
	ErrMessengerAccountTaken  = &Refusal{Status: 409, Detail: "This account is already linked to another AgentArea account"}
	ErrLinkOfferForeign       = &Refusal{Status: 403, Detail: "Only a member of the bot's workspace can link this account"}
	ErrRemovalNeedsDirectory  = &Refusal{Status: 500, Detail: "Member removal needs the identity directory"}
	ErrLogoTooLarge           = &Refusal{Status: 413, Detail: "Logo exceeds the 1048576-byte limit"}
	ErrLogoType               = &Refusal{Status: 422, Detail: "Logo must be a PNG, JPEG or WebP image"}
	ErrInvitationArchived     = &Refusal{Status: 410, Detail: "This workspace is archived"}
	ErrWorkspaceNotFound      = &Refusal{Status: 404, Detail: "Workspace not found"}
	ErrNoLogoStore            = errors.New("workspace logos need the object store, which is not wired")
	ErrPersonalWorkspaceNamed = errors.New("personal workspace cannot be named")
)

// LogoMaxBytes is LOGO_MAX_BYTES.
const LogoMaxBytes = 1024 * 1024

// LogoContentType is logo_content_type: the image type by magic bytes.
func LogoContentType(data []byte) (string, bool) {
	switch {
	case len(data) >= 8 && string(data[:8]) == "\x89PNG\r\n\x1a\n":
		return "image/png", true
	case len(data) >= 3 && string(data[:3]) == "\xff\xd8\xff":
		return "image/jpeg", true
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return "image/webp", true
	}
	return "", false
}

// ExternalIdentity is a live user_external_identities row; Username and
// DisplayName are how the messenger named the account when it was linked,
// nil for a row linked before they were kept.
type ExternalIdentity struct {
	ID          string
	Provider    string
	ExternalID  string
	Username    *string
	DisplayName *string
	CreatedAt   time.Time
}

// LinkTTLSeconds is LINK_TTL_SECONDS.
const LinkTTLSeconds = 600

// MessengerAccount is a messenger account and how the messenger named it
// when it was linked; Username and Name are "" when it named nothing.
type MessengerAccount struct {
	Provider   string `json:"provider"`
	ExternalID string `json:"external_id"`
	Username   string `json:"username,omitempty"`
	Name       string `json:"name,omitempty"`
}

// LinkOffer is the account a bot offered a link code for, and the bot: the workspace and
// source it belongs to, and its @username. Only a member of that workspace may take the code.
type LinkOffer struct {
	MessengerAccount
	WorkspaceID string `json:"workspace_id"`
	SourceID    string `json:"source_id"`
	Bot         string `json:"bot,omitempty"`
}

// Who already holds an offered account, as an offer's preview names it.
const (
	OfferHeldByYou     = "you"
	OfferHeldByAnother = "another_account"
)
