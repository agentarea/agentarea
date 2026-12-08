package domain

import "time"

// FolderLink is a folder's link: whoever signs in through it joins the
// folder with its roles. AppRole is "" for none; EmailDomain, when set, admits
// only people who verified an address there.
type FolderLink struct {
	ID          string
	WorkspaceID string
	ProjectID   string
	Token       string
	Role        string
	AppRole     string
	EmailDomain *string
	CreatedBy   string
	CreatedAt   time.Time
	RevokedAt   *time.Time
}

// Folder link refusals.
var (
	ErrFolderLinkNotFound = &Refusal{Status: 404, Detail: "This link is turned off or does not exist"}
	ErrFolderLinkRole     = &Refusal{Status: 422, Detail: "A link gives the viewer or editor role on the folder"}
	ErrFolderLinkDomain   = &Refusal{Status: 403, Detail: "This link admits only addresses at the domain it names; verify such an address first"}
	ErrFolderLinkSession  = &Refusal{Status: 403, Detail: "A link is joined from a signed-in browser session"}
)
