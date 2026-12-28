package service

import (
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/domain"
)

// acceptAddressed accepts, for a user signing in, every pending invitation
// addressed to an email they verified: reading the code sent there proves the
// address as well as the invitation's link does, so someone invited by email
// who signs up from an agent's sign-in page is in once they verify it.
func (s *Service) acceptAddressed(ctx context.Context, p authn.Principal) error {
	if p.Email == "" || s.d.Directory == nil {
		return nil
	}
	pending, err := s.addressedTo(ctx, p.Email)
	if err != nil || len(pending) == 0 {
		return err
	}
	who, err := s.d.Directory.Lookup(ctx, p.UserID)
	if err != nil || who == nil || len(who.VerifiedEmails) == 0 {
		return err
	}
	verified := func(inv domain.Invitation) bool {
		return inv.Email != nil && slices.ContainsFunc(who.VerifiedEmails, func(e string) bool { return fold(e) == fold(*inv.Email) })
	}
	var accepted []domain.Invitation
	err = s.d.DB.Global().Write(ctx, func(ctx context.Context, q db.Querier) error {
		pending, err := s.d.Store.PendingInvitationsAddressedTo(ctx, q, p.Email)
		if err != nil {
			return err
		}
		at := s.utc()
		for _, inv := range pending {
			if inv.Status != domain.StatusPending || !at.Before(inv.ExpiresAt) || !verified(inv) {
				continue
			}
			if err := s.openWorkspace(ctx, q, inv.WorkspaceID); errors.Is(err, domain.ErrInvitationArchived) {
				continue
			} else if err != nil {
				return err
			}
			if err := s.d.Store.MarkAccepted(ctx, q, uuid.MustParse(inv.ID), p.UserID, at, s.local()); err != nil {
				return err
			}
			inv.Status, inv.AcceptedAt, inv.AcceptedByUserID = domain.StatusAccepted, &at, &p.UserID
			accepted = append(accepted, inv)
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, inv := range accepted {
		s.log.InfoContext(ctx, "Accepted an invitation sent to the user's verified address", "user_id", p.UserID, "workspace_id", inv.WorkspaceID, "invitation_id", inv.ID)
		if err := s.admit(ctx, inv, p.UserID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) addressedTo(ctx context.Context, email string) ([]domain.Invitation, error) {
	q, release, err := s.d.DB.Global().Read(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	return s.d.Store.PendingInvitationsAddressedTo(ctx, q, email)
}
