package service

import (
	"context"
	"errors"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/durable"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/store"
)

// errCancelNeedsExecutor: cancelling a removed member's or an archived workspace's runs needs the Temporal client.
var errCancelNeedsExecutor = errors.New("cancelling runs needs the workflow executor, which is not wired")

// MemberRuns is how many runs userID started in ws that have not finished.
func (s *Surface) MemberRuns(ctx context.Context, ws scope.Workspace, userID string) (int, error) {
	var n int
	err := s.readIn(ctx, ws, func(sess db.Session) error {
		runs, err := store.Runs{}.UnfinishedRunsBy(ctx, sess, userID, s.d.Now())
		n = len(runs)
		return err
	})
	return n, err
}

// CancelRunsOf cancels every run userID started in sess's workspace at or before before that has
// not finished, as cancelling one does: a scheduled run's delayed workflow, any other run's
// workflow, then the task stored cancelled unless it ended meanwhile. A workflow already gone is
// not an error; run again, it finds none.
func (s *Surface) CancelRunsOf(ctx context.Context, sess db.Session, userID string, before time.Time) (int, error) {
	runs, err := store.Runs{}.UnfinishedRunsBy(ctx, sess, userID, before)
	if err != nil {
		return 0, err
	}
	return s.cancelRuns(ctx, sess, runs)
}

// CancelRunsIn cancels every run of sess's workspace that has not finished, as CancelRunsOf does.
func (s *Surface) CancelRunsIn(ctx context.Context, sess db.Session) (int, error) {
	runs, err := store.Runs{}.UnfinishedRuns(ctx, sess)
	if err != nil {
		return 0, err
	}
	return s.cancelRuns(ctx, sess, runs)
}

func (s *Surface) cancelRuns(ctx context.Context, sess db.Session, runs []store.UnfinishedRun) (int, error) {
	if len(runs) == 0 {
		return 0, nil
	}
	if s.d.Executor == nil {
		return 0, errCancelNeedsExecutor
	}
	for i, r := range runs {
		workflow := r.ExecutionID
		if r.Status == "scheduled" || workflow == "" {
			workflow = "task-" + r.TaskID
		}
		if err := s.d.Executor.Cancel(ctx, workflow); err != nil && !errors.Is(err, durable.ErrNotFound) {
			return i, err
		}
		if _, err := (store.Runs{}).CancelUnfinished(ctx, sess, r.TaskID, s.d.Now()); err != nil {
			return i, err
		}
	}
	return len(runs), nil
}
