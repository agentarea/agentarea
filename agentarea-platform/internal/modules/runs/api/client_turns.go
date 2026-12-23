package api

import (
	"context"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
)

// ClientTurns fails the turns in progress on a client's runner when the
// client leaves the machine that runs them; they are not assigned again.
type ClientTurns interface {
	// StopClientTurns fails, with reason, the turn in progress of each of the
	// workspace's unended runs on the client.
	StopClientTurns(ctx context.Context, ws scope.Workspace, clientID, reason string) error
}
