package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/durable"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/store"
)

// StopClientTurns fails the turn in progress of every unended run of the
// workspace on the client's runner, with reason; a run whose workflow already
// closed is passed over.
func (s *Surface) StopClientTurns(ctx context.Context, ws scope.Workspace, clientID, reason string) error {
	sess, release, err := s.d.DB.Read(ctx, ws)
	if err != nil {
		return err
	}
	ids, err := store.Runs{}.UnfinishedRunnerTasks(ctx, sess, clientID)
	release()
	if err != nil {
		return fmt.Errorf("runs of client %s: %w", clientID, err)
	}
	var errs []error
	for _, id := range ids {
		err := s.d.Executor.Signal(ctx, id, api.SignalRunnerUnbound, api.RunnerUnboundSignal{Reason: reason})
		if err != nil && !errors.Is(err, durable.ErrNotFound) {
			errs = append(errs, fmt.Errorf("stop the turn of %s: %w", id, err))
		}
	}
	return errors.Join(errs...)
}
