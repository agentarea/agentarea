package api

import (
	"context"
	"errors"
)

// Mail is a message the platform sends a person in its own name.
type Mail struct {
	Subject string
	Text    string
	// HTML empty sends the text alone.
	HTML string
}

// ErrNoAddress is a user the identity provider holds no email for.
var ErrNoAddress = errors.New("the identity provider holds no email for this user")

// UserMail sends the platform's own mail to a user at the address their identity holds.
type UserMail interface {
	// MailUser returns ErrNoAddress when the user has no email; an unreachable identity
	// provider or a failed send is returned as is, for the caller to retry.
	MailUser(ctx context.Context, userID string, m Mail) error
}
