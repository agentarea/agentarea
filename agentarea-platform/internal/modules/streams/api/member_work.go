package api

import (
	"context"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
)

// MemberWork is streams' side of removing a member: what they own and the remover's choice.
type MemberWork interface {
	// MemberWork is how many of the member's triggers are active and of their stream sources run.
	MemberWork(ctx context.Context, ws scope.Workspace, userID string) (triggers, sources int, err error)
	// RecordRemovalChoice writes the choice of by, keep or stop, in the removal's transaction s.
	RecordRemovalChoice(ctx context.Context, s db.Session, userID, by, work string) error
}
