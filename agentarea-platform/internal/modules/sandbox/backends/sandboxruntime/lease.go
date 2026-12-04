package sandboxruntime

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// SetSaveGrace is how long the provider keeps a sandbox past the manager's lease, the time the
// reaper has to save its files before it deletes it (AGENTAREA_SANDBOX_SAVE_GRACE).
func (m *Manager) SetSaveGrace(d time.Duration) { m.saveGrace = d }

// renewProvider sets the provider's lease: the manager's, ttl, and the save grace after it.
func (m *Manager) renewProvider(ctx context.Context, session *Session, ttl time.Duration) error {
	return m.provider.Renew(ctx, session, ttl+m.saveGrace)
}

// ShortenLease ends the task's lease within ttl, when it would end later: the task no longer
// needs its sandbox (it ended, or awaits a follow-up). The reaper then saves the sandbox's files
// and deletes it; demand before that renews the lease as usual. A task with no sandbox is left
// as it is.
func (m *Manager) ShortenLease(ctx context.Context, workspaceID, taskID string, ttl time.Duration) error {
	if workspaceID == "" || taskID == "" {
		return fmt.Errorf("workspace_id and task_id are required")
	}
	ctx, release, err := m.BeginOperation(ctx, workspaceID, taskID)
	if err != nil {
		return err
	}
	defer release()
	session, err := m.store.Get(ctx, m.provider.Name(), workspaceID, taskID)
	if errors.Is(err, ErrSessionNotFound) || errors.Is(err, ErrSessionQuarantined) {
		return nil
	}
	if err != nil {
		return err
	}
	if session.WorkspaceID != workspaceID {
		return fmt.Errorf("sandbox session workspace mismatch")
	}
	until := time.Now().UTC().Add(ttl)
	if !session.ExpiresAt.After(until) {
		return nil
	}
	session.ExpiresAt = until
	return m.store.Put(ctx, session)
}

// ReapExpired saves the files of every sandbox whose lease ended by now, then deletes it. A
// sandbox whose save fails is kept for the next pass; the provider lets it go only after the
// save grace. It returns the sandboxes deleted.
func (m *Manager) ReapExpired(ctx context.Context, now time.Time) (int, error) {
	due, err := m.store.dueLeases(ctx, m.provider.Name(), now)
	if err != nil {
		return 0, err
	}
	reaped := 0
	var errs []error
	for _, lease := range due {
		done, err := m.reap(ctx, lease.WorkspaceID, lease.TaskID, now)
		if err != nil {
			errs = append(errs, fmt.Errorf("task %s: %w", lease.TaskID, err))
		}
		if done {
			reaped++
		}
	}
	return reaped, errors.Join(errs...)
}

func (m *Manager) reap(ctx context.Context, workspaceID, taskID string, now time.Time) (bool, error) {
	ctx, release, err := m.beginRetirement(ctx, workspaceID, taskID)
	if err != nil {
		return false, err
	}
	defer release()
	session, err := m.store.Get(ctx, m.provider.Name(), workspaceID, taskID)
	if errors.Is(err, ErrSessionNotFound) {
		return false, m.store.forgetLease(ctx, m.provider.Name(), workspaceID, taskID)
	}
	if errors.Is(err, ErrSessionQuarantined) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if session.ExpiresAt.After(now) {
		return false, nil
	}
	if err := m.retire(ctx, session, "lease_expired"); err != nil {
		return false, err
	}
	return true, nil
}
