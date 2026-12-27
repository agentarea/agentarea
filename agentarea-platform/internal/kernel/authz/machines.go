package authz

import (
	"context"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
)

// MayDirectMachine is whether c may have a harness turn on machineID do what they say: on a
// personal machine its owner alone, speaking for themselves and not a model in one of their
// turns; on a workspace's anyone who may use the client bound to it, which is asked where the
// client is.
func MayDirectMachine(ctx context.Context, g Checker, c authn.Caller, machineID string) (bool, error) {
	personal, err := g.Check(ctx, c.GraphSubject(), RelPersonal, TypeDataplane, machineID)
	if err != nil || !personal {
		return err == nil, err
	}
	if c.ActsAsAgent() || (c.Credential != nil && c.Credential.Kind == authn.KindTurn) {
		return false, nil
	}
	return g.Check(ctx, c.GraphSubject(), CanRun, TypeDataplane, machineID)
}
