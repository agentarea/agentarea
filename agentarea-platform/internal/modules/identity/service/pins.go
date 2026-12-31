package service

import (
	"context"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/domain"
)

// Pins are what the caller keeps at hand in the workspace, for themselves.
func (s *Service) Pins(ctx context.Context, c authn.Caller) ([]domain.Pin, error) {
	if err := pinner(c); err != nil {
		return nil, err
	}
	sess, release, err := s.d.DB.Read(ctx, c.Workspace)
	if err != nil {
		return nil, err
	}
	defer release()
	return s.d.Store.Pins(ctx, sess, c.UserID)
}

// SetPins replaces the caller's pins with these, in this order.
func (s *Service) SetPins(ctx context.Context, c authn.Caller, pins []domain.Pin) ([]domain.Pin, error) {
	if err := pinner(c); err != nil {
		return nil, err
	}
	if err := domain.ValidPins(pins); err != nil {
		return nil, err
	}
	err := s.d.DB.Write(ctx, c.Workspace, func(ctx context.Context, sess db.Session) error {
		return s.d.Store.ReplacePins(ctx, sess, c.UserID, pins, s.utc())
	})
	if err != nil {
		return nil, err
	}
	return pins, nil
}

// WorkspacePins are what the workspace keeps at hand for every member.
func (s *Service) WorkspacePins(ctx context.Context, c authn.Caller) ([]domain.Pin, error) {
	if err := pinner(c); err != nil {
		return nil, err
	}
	sess, release, err := s.d.DB.Read(ctx, c.Workspace)
	if err != nil {
		return nil, err
	}
	defer release()
	return s.d.Store.WorkspacePins(ctx, sess)
}

// SetWorkspacePins replaces the workspace's pins with these, in this order; an administrator's.
func (s *Service) SetWorkspacePins(ctx context.Context, c authn.Caller, pins []domain.Pin) ([]domain.Pin, error) {
	if err := pinner(c); err != nil {
		return nil, err
	}
	if err := s.requireAdmin(ctx, &c); err != nil {
		return nil, err
	}
	if err := domain.ValidPins(pins); err != nil {
		return nil, err
	}
	err := s.d.DB.Write(ctx, c.Workspace, func(ctx context.Context, sess db.Session) error {
		return s.d.Store.ReplaceWorkspacePins(ctx, sess, pins, s.utc())
	})
	if err != nil {
		return nil, err
	}
	return pins, nil
}

// pinner refuses an agent's turn: what is at hand is a person's.
func pinner(c authn.Caller) error {
	if c.Credential != nil && c.Credential.Kind == authn.KindTurn {
		return domain.ErrPinsNoAgent
	}
	if c.UserID == "" {
		return authn.ErrNoPrincipal
	}
	return nil
}
