package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/store"
)

// stopEnd is how a task whose run left it open is stored ended: cancelled when
// it was stopped, failed when its run was lost.
type stopEnd struct {
	Status, FailureReason, Reason string
	// By is who stopped it, nil when nobody did.
	By map[string]any
}

// closedHere marks the end row written for a task no run closed.
const closedHere = "closed_without_run"

// closeStopped stores a task whose run is over, or never started, ended as
// end says, with the task.cancelled or task.failed row its run would have
// written, and publishes that row. Only a task with no run left to record its
// end is closed here, and only while its status is still t's, as the caller
// read it: false when it ended or a launch stored it started meanwhile. A retry after the end was
// stored but not published publishes it again.
func closeStopped(ctx context.Context, database db.Database, ev TaskEvents, ws scope.Workspace, t Task, end stopEnd, now time.Time) (bool, error) {
	taskID := t.ID
	eventType := domain.EventTaskCancelled
	if end.Status == "failed" {
		eventType = domain.EventTaskFailed
	}
	var row domain.Entry
	closed, publish := false, false
	err := database.Write(ctx, ws, func(ctx context.Context, tx db.Session) error {
		ended, err := store.Runs{}.EndUnfinished(ctx, tx, taskID, t.Status, end.Status, end.Reason, now)
		if err != nil {
			return err
		}
		last, logged, err := store.Runs{}.LastEntry(ctx, tx, taskID)
		if err != nil {
			return err
		}
		if !ended {
			if logged && last.Meta[closedHere] == true {
				row = domain.Entry{Seq: last.Seq, EventID: last.EventID, Kind: domain.KindEvent, Name: last.Name, Meta: last.Meta, OccurredAt: &now}
				publish = true
			}
			return nil
		}
		closed, publish = true, true
		ref, err := store.Runs{}.Task(ctx, tx, taskID)
		if err != nil {
			return err
		}
		next := int64(0)
		if logged {
			next = last.Seq + 1
		}
		data := map[string]any{
			"success": false, "status": end.Status, "failure_reason": end.FailureReason, "error": end.Reason,
			"task_id": taskID, "agent_id": t.AgentID, closedHere: true,
		}
		if end.By != nil {
			data["cancelled_by"] = end.By
		}
		row = domain.Entry{Seq: next, EventID: store.NewEventID(), Kind: domain.KindEvent, Name: eventType, OccurredAt: &now}
		if t.ExecutionID != nil {
			row.ExecutionID = *t.ExecutionID
			data["execution_id"] = *t.ExecutionID
		}
		row.Meta = domain.StorableMap(domain.EnsureTerminalMessage(eventType, data))
		if err := (store.Runs{}).InsertEntry(ctx, tx, ref, row, t.CreatedBy); err != nil {
			return err
		}
		e, ok := domain.RowEvent(row, now)
		if !ok {
			return fmt.Errorf("the end row of task %s is no event", taskID)
		}
		return store.Runs{}.InsertTaskEvent(ctx, tx, taskID, e, t.CreatedBy, now)
	})
	if err != nil || !publish {
		return closed, err
	}
	name, data, ok := domain.FeedEvent(row, nil)
	if !ok {
		return closed, fmt.Errorf("the end row of task %s has no feed event", taskID)
	}
	seq := row.Seq
	if err := ev.Submit(ctx, taskEvent(taskID, ws.ID(), name, row.EventID, now, domain.StorableMap(data), &seq)); err != nil {
		return closed, fmt.Errorf("publish %s of task %s: %w", name, taskID, err)
	}
	return closed, nil
}

// CloseStoppedTask ends a task the run p delegated once the child's run is
// over or never started, unless that run recorded its end itself: cancelled
// when the delegating run was stopped, failed when the child's run was lost.
func (s *Service) CloseStoppedTask(ctx context.Context, p Principal, taskID, status, reason string) (bool, error) {
	ws, err := workspace(p)
	if err != nil {
		return false, err
	}
	if s.d.Events == nil {
		return false, errors.New("closing a stopped task publishes its end; it needs a broker")
	}
	end := stopEnd{Status: "cancelled", FailureReason: "cancelled", Reason: reason, By: map[string]any{"type": "agent", "id": p.AgentID}}
	switch status {
	case "cancelled":
	case "failed":
		end = stopEnd{Status: "failed", FailureReason: "run_lost", Reason: reason}
	default:
		return false, nonRetryable("ValueError", "a stopped task ends cancelled or failed, not "+status, nil)
	}
	t, ok, err := loadTask(ctx, s.d.DB, ws, taskID)
	if err != nil || !ok {
		return false, err
	}
	return closeStopped(ctx, s.d.DB, s.d.Events, ws, t, end, s.now())
}
