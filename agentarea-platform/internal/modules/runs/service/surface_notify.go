package service

import (
	"context"
	"errors"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/durable"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

// Notify queues a monitor's notice into the task's run; a task that has
// finished its turn (completed, a session waiting for a follow-up included),
// stopped, or whose workflow is gone, has ended.
func (s *Surface) Notify(ctx context.Context, ws scope.Workspace, n api.RunNotice) (api.NoticeResult, error) {
	t, ok, err := s.loadTask(ctx, ws, n.TaskID)
	if err != nil {
		return api.NoticeResult{}, err
	}
	if !ok || t.Status == "completed" || t.Status == "blocked" || stoppedStatuses(t.Status) {
		return api.NoticeResult{Ended: true}, nil
	}
	if t.ExecutionID == nil || *t.ExecutionID == "" {
		return api.NoticeResult{}, nil
	}
	if n.Claim != nil {
		claimed, err := n.Claim.Claim(ctx, t.ID)
		if err != nil {
			return api.NoticeResult{}, err
		}
		if !claimed {
			return api.NoticeResult{Delivered: true}, nil
		}
	}
	err = s.d.Executor.Signal(ctx, *t.ExecutionID, api.SignalWorkflowCommand, api.WorkflowCommandSignal{
		Command: api.CommandQueueMessage,
		Payload: map[string]any{"message": n.Message, "sender": map[string]any{"type": api.SenderStream, "id": n.MonitorID, "name": n.Stream}},
	})
	if err == nil {
		return api.NoticeResult{Delivered: true}, nil
	}
	if n.Claim != nil {
		if rerr := n.Claim.Release(ctx); rerr != nil {
			return api.NoticeResult{}, errors.Join(err, rerr)
		}
	}
	if errors.Is(err, durable.ErrNotFound) {
		return api.NoticeResult{Ended: true}, nil
	}
	return api.NoticeResult{}, err
}
