package service

import (
	"context"
	"fmt"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/domain"
)

// UserMail is api.UserMail over the directory and the platform's mailer; both must be set.
type UserMail struct{ S *Service }

// MailUser sends m to the email userID's identity holds.
func (u UserMail) MailUser(ctx context.Context, userID string, m api.Mail) error {
	rec, err := u.S.d.Directory.Lookup(ctx, userID)
	if err != nil {
		return fmt.Errorf("look up the email of user %s: %w", userID, err)
	}
	if rec == nil || rec.Email == nil || *rec.Email == "" {
		return fmt.Errorf("user %s: %w", userID, api.ErrNoAddress)
	}
	return u.S.d.Mailer.Send(ctx, domain.Email{To: *rec.Email, Subject: m.Subject, TextBody: m.Text, HTMLBody: m.HTML})
}
