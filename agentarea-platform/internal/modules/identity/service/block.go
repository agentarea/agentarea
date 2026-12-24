package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
)

// Blocker is a directory that can shut a person out.
type Blocker interface {
	// Block stops userID signing in and ends the sessions it has;
	// domain.ErrNoIdentity for nobody.
	Block(ctx context.Context, userID string) error
	// Unblock lets userID sign in again.
	Unblock(ctx context.Context, userID string) error
}

var errCannotBlock = errors.New("the identity provider of this deployment cannot block a person")

// BlockUser shuts userID out. The block recorded first refuses every credential
// they hold, whatever it is and whoever issued it (the gate asks on each
// request); then the identity provider ends their sign-in. It returns how many
// API keys were on; a provider that fails leaves the block standing.
func (s *Service) BlockUser(ctx context.Context, userID, reason string) (keys int64, err error) {
	recorded := s.d.DB.Global().Write(ctx, func(ctx context.Context, q db.Querier) error {
		now := s.d.Now()
		if err := s.d.Store.RecordBlock(ctx, q, userID, reason, now); err != nil {
			return err
		}
		keys, err = s.d.Store.DeactivateEveryAPIKeyOf(ctx, q, userID, now)
		return err
	})
	if recorded != nil {
		keys, recorded = 0, fmt.Errorf("record the block: %w", recorded)
	}
	return keys, errors.Join(recorded, s.atProvider(func(b Blocker) error { return b.Block(ctx, userID) }))
}

// UnblockUser lets userID back in, and reports whether they were blocked. The
// API keys the block turned off stay off.
func (s *Service) UnblockUser(ctx context.Context, userID string) (was bool, err error) {
	if err := s.atProvider(func(b Blocker) error { return b.Unblock(ctx, userID) }); err != nil {
		return false, err
	}
	err = s.d.DB.Global().Write(ctx, func(ctx context.Context, q db.Querier) error {
		was, err = s.d.Store.DropBlock(ctx, q, userID)
		return err
	})
	return was, err
}

func (s *Service) atProvider(do func(Blocker) error) error {
	blocker, ok := s.d.Directory.(Blocker)
	if !ok {
		return errCannotBlock
	}
	return do(blocker)
}

// WorkspaceIDsOf is every workspace userID owns or is a member of.
func (s *Service) WorkspaceIDsOf(ctx context.Context, userID string) (ids []string, err error) {
	err = s.d.DB.Global().Write(ctx, func(ctx context.Context, q db.Querier) error {
		ids, err = s.d.Store.WorkspaceIDsOf(ctx, q, userID)
		return err
	})
	return ids, err
}
