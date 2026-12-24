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
}

var errCannotBlock = errors.New("the identity provider of this deployment cannot block a person")

// BlockUser shuts userID out: no sign-in, no session, and every API key it made
// in any workspace off. It returns how many keys were on. The keys go first,
// so a provider that is down does not leave them working.
func (s *Service) BlockUser(ctx context.Context, userID string) (keys int64, err error) {
	blocker, ok := s.d.Directory.(Blocker)
	if !ok {
		return 0, errCannotBlock
	}
	err = s.d.DB.Global().Write(ctx, func(ctx context.Context, q db.Querier) error {
		keys, err = s.d.Store.DeactivateEveryAPIKeyOf(ctx, q, userID, s.d.Now())
		return err
	})
	if err != nil {
		return 0, fmt.Errorf("turn off its API keys: %w", err)
	}
	return keys, blocker.Block(ctx, userID)
}
