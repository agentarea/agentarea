package sandboxruntime

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// SetPauseTTL is how long a sandbox whose lease ended is kept paused before the reaper deletes
// it (AGENTAREA_SANDBOX_PAUSE_TTL); zero deletes it when its lease ends. It must be called after
// SetSaveGrace and before the manager serves work.
func (m *Manager) SetPauseTTL(d time.Duration) error {
	if d < 0 {
		return fmt.Errorf("AGENTAREA_SANDBOX_PAUSE_TTL must be non-negative")
	}
	if d > 0 {
		if _, ok := m.provider.(Pauser); !ok {
			return fmt.Errorf("AGENTAREA_SANDBOX_PAUSE_TTL is set, but sandbox provider %s cannot pause a sandbox", m.provider.Name())
		}
		if m.store.ttl <= d+m.saveGrace {
			return fmt.Errorf("AGENTAREA_SANDBOX_SESSION_TTL must outlive AGENTAREA_SANDBOX_PAUSE_TTL plus AGENTAREA_SANDBOX_SAVE_GRACE, or a paused sandbox loses its record")
		}
	}
	m.pauseTTL = d
	return nil
}

// pause saves the live session's files, then pauses it for the pause TTL. The session is
// recorded paused before the provider is asked, and put back on its ended lease when the pause
// fails, so the next pass tries again; a record that cannot be put back says paused about a
// running sandbox, which a resume leaves running and the reaper deletes as it would a paused one.
func (m *Manager) pause(ctx context.Context, session *Session) error {
	pauser, ok := m.provider.(Pauser)
	if !ok {
		return fmt.Errorf("sandbox provider %s cannot pause a sandbox", m.provider.Name())
	}
	if err := m.saveSession(ctx, session); err != nil {
		if sessionAlreadyGone(err) {
			return errors.Join(m.observeMissing(ctx, session), m.store.DeleteIfSession(ctx, session))
		}
		return fmt.Errorf("save the files of sandbox %s before it pauses: %w", session.ID, err)
	}
	now := time.Now().UTC()
	leaseEnded := session.ExpiresAt
	session.Paused, session.ExpiresAt = true, now.Add(m.pauseTTL)
	if err := m.store.Put(ctx, session); err != nil {
		return err
	}
	if err := pauser.Pause(ctx, session, m.pauseTTL+m.saveGrace); err != nil {
		if sessionAlreadyGone(err) {
			return errors.Join(m.observeMissing(ctx, session), m.store.DeleteIfSession(ctx, session))
		}
		session.Paused, session.ExpiresAt = false, leaseEnded
		return errors.Join(fmt.Errorf("pause sandbox %s: %w", session.ID, err), m.store.Put(ctx, session))
	}
	return m.observeLease(ctx, session, "paused", now)
}

// deletePaused deletes a paused session as it is: its files were saved when it paused.
func (m *Manager) deletePaused(ctx context.Context, session *Session, reason string) error {
	if err := m.deleteSession(ctx, session, reason); err != nil {
		return err
	}
	return m.store.DeleteIfSession(ctx, session)
}

// resumeHeld resumes session, read under the task's creation lock: the lock is what keeps two
// demands from resuming one sandbox twice, the second reading it running and only renewing it.
func (m *Manager) resumeHeld(ctx context.Context, session *Session) error {
	if !session.Paused {
		return nil
	}
	pauser, ok := m.provider.(Pauser)
	if !ok {
		return fmt.Errorf("sandbox %s is paused, but provider %s cannot resume it", session.ID, m.provider.Name())
	}
	if err := pauser.Resume(ctx, session, m.activeLeaseTTL+m.saveGrace); err != nil {
		return fmt.Errorf("resume sandbox %s: %w", session.ID, err)
	}
	session.Paused = false
	return nil
}
