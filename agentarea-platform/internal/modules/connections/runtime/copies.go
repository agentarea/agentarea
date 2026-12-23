package runtime

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/gateway"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/store"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/service"
)

// ReasonTaskEnded is a task's copy stopped because the task ended.
const ReasonTaskEnded = "task_ended"

var _ service.RuntimeTasks = (*Runtime)(nil)

// perTask is json_spec.per_task: the connection runs one copy of its server
// for each task, so tasks at once share no process, tabs or session.
func perTask(js map[string]any) bool {
	on, _ := js["per_task"].(bool)
	return on
}

// loadFor resolves the workload a call goes to: the connection's own, or its
// copy for taskID when it runs one per task. A call outside a task goes to
// the connection's own.
func (r *Runtime) loadFor(ctx context.Context, connectionID, taskID string) (loaded, error) {
	l, err := r.load(ctx, connectionID)
	if err != nil || taskID == "" || l.container == nil || !perTask(l.container.Spec) {
		return l, err
	}
	conn, err := parseID(connectionID)
	if err != nil {
		return loaded{}, err
	}
	id := copyID(conn, taskID)
	target := gateway.Target{InstanceID: id.String(), WorkspaceID: l.target.WorkspaceID, ConnectionID: connectionID, TaskID: taskID}
	if err := r.ensureCopy(ctx, target); err != nil {
		return loaded{}, err
	}
	if l, err = r.load(ctx, id.String()); err != nil {
		return loaded{}, err
	}
	l.target = target
	return l, nil
}

func copyID(connection uuid.UUID, taskID string) uuid.UUID {
	return uuid.NewSHA1(connection, []byte(taskID))
}

// TaskRuns is whether the server a task's calls to a connection go to is
// ready now. It starts and records nothing.
func (r *Runtime) TaskRuns(ctx context.Context, connectionID, taskID string) (bool, error) {
	l, err := r.load(ctx, connectionID)
	if err != nil || l.container == nil {
		return false, err
	}
	id := connectionID
	if perTask(l.container.Spec) {
		conn, err := parseID(connectionID)
		if err != nil {
			return false, err
		}
		id = copyID(conn, taskID).String()
	}
	row, err := r.loadRow(ctx, id)
	if errors.Is(err, gateway.ErrInstanceNotFound) {
		return false, nil
	}
	return row.LifecycleState == "ready", err
}

// ensureCopy records a task's copy. Its row goes when it stops, so a call
// that waited for the reaper records it again.
func (r *Runtime) ensureCopy(ctx context.Context, t gateway.Target) error {
	if t.TaskID == "" {
		return nil
	}
	id, err := parseID(t.InstanceID)
	if err != nil {
		return err
	}
	conn, err := parseID(t.ConnectionID)
	if err != nil {
		return err
	}
	if err := r.d.DB.Global().Write(ctx, func(ctx context.Context, q db.Querier) error {
		return store.New(q).EnsureCopy(ctx, store.EnsureCopyParams{InstanceID: id,
			ConnectionID: uuid.NullUUID{UUID: conn, Valid: true}, TaskID: t.TaskID})
	}); err != nil {
		return fmt.Errorf("record the copy of MCP instance %s for task %s: %w", t.ConnectionID, t.TaskID, err)
	}
	return nil
}

func (r *Runtime) isCopy(ctx context.Context, instanceID string) (bool, error) {
	id, err := parseID(instanceID)
	if err != nil {
		return false, err
	}
	var keeps bool
	err = r.readQ(ctx, func(s *store.Queries) error {
		keeps, err = s.KeepsFiles(ctx, id)
		return err
	})
	if err != nil {
		return false, fmt.Errorf("read whether MCP workload %s is a task's copy: %w", instanceID, err)
	}
	return !keeps, nil
}

// forgetCopy drops the row of a copy that stopped: its task's next call
// makes it again.
func (r *Runtime) forgetCopy(ctx context.Context, inst *instance) error {
	if inst.TaskID == "" {
		return nil
	}
	r.clearFailure(inst.ID)
	id, err := parseID(inst.ID)
	if err != nil {
		return err
	}
	return r.d.DB.Global().Write(ctx, func(ctx context.Context, q db.Querier) error { return store.New(q).DeleteDormantCopy(ctx, id) })
}

// retireCopies stops every copy of a connection about to change or go;
// ErrInstanceBusy while one serves a call.
func (r *Runtime) retireCopies(ctx context.Context, connectionID, reason string) error {
	conn, err := parseID(connectionID)
	if err != nil {
		return err
	}
	return r.stopCopies(ctx, reason, func(s *store.Queries) ([]uuid.UUID, error) {
		return s.CopiesOfConnection(ctx, uuid.NullUUID{UUID: conn, Valid: true})
	})
}

// ReleaseTask stops the copies a task that ended ran, so what they held goes
// to the tasks that wait for it.
func (r *Runtime) ReleaseTask(ctx context.Context, workspaceID, taskID string) error {
	return r.stopCopies(ctx, ReasonTaskEnded, func(s *store.Queries) ([]uuid.UUID, error) {
		return s.CopiesOfTask(ctx, store.CopiesOfTaskParams{TaskID: taskID, WorkspaceID: workspaceID})
	})
}

func (r *Runtime) stopCopies(ctx context.Context, reason string, list func(*store.Queries) ([]uuid.UUID, error)) error {
	var ids []uuid.UUID
	if err := r.readQ(ctx, func(s *store.Queries) error {
		var err error
		ids, err = list(s)
		return err
	}); err != nil {
		return fmt.Errorf("list the task copies of an MCP server: %w", err)
	}
	// None is stopped while one is busy: a refused change leaves every task as it was.
	for _, id := range ids {
		if err := r.readQ(ctx, func(s *store.Queries) error {
			active, err := s.LiveLeaseExists(ctx, id)
			if err == nil && active {
				return gateway.ErrInstanceBusy
			}
			return err
		}); err != nil {
			return err
		}
	}
	var errs []error
	for _, id := range ids {
		if err := r.stopCopy(ctx, id, reason); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (r *Runtime) stopCopy(ctx context.Context, id uuid.UUID, reason string) error {
	return r.withInstanceLock(ctx, id.String(), func(ctx context.Context) error {
		inst, err := r.loadContainer(ctx, id.String())
		if errors.Is(err, gateway.ErrInstanceNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		var active bool
		if err := r.readQ(ctx, func(s *store.Queries) error {
			active, err = s.LiveLeaseExists(ctx, id)
			return err
		}); err != nil {
			return err
		}
		if active {
			return gateway.ErrInstanceBusy
		}
		if err := r.resolveForRemoval(ctx, inst); err != nil {
			return err
		}
		if err := r.retireNow(ctx, id, inst, reason); err != nil {
			return err
		}
		return r.forgetCopy(ctx, inst)
	})
}
