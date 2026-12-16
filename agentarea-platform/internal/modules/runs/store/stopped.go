package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
)

// EndUnfinished stores a task ended in status while its status is still expected, which has not
// ended; false when it changed meanwhile or had ended.
func (Runs) EndUnfinished(ctx context.Context, s db.Session, taskID, expected, status, errText string, now time.Time) (bool, error) {
	id, err := parseUUID("task id", taskID)
	if err != nil {
		return false, err
	}
	n, err := New(s.Q()).EndUnfinishedTask(ctx, EndUnfinishedTaskParams{
		Status: status, Error: text(errText), Now: naive(now), ID: id, WorkspaceID: s.Workspace().ID(), Expected: expected,
	})
	return n > 0, err
}

// LoggedEntry is a log row as its last write left it.
type LoggedEntry struct {
	Seq     int64
	EventID string
	Name    string
	Meta    map[string]any
}

// LastEntry is the task's newest log row; false when its log is empty.
func (Runs) LastEntry(ctx context.Context, s db.Session, taskID string) (LoggedEntry, bool, error) {
	id, err := parseUUID("task id", taskID)
	if err != nil {
		return LoggedEntry{}, false, err
	}
	r, err := New(s.Q()).LastEntry(ctx, LastEntryParams{TaskID: id, WorkspaceID: s.Workspace().ID()})
	if errors.Is(err, pgx.ErrNoRows) {
		return LoggedEntry{}, false, nil
	}
	if err != nil {
		return LoggedEntry{}, false, err
	}
	var meta map[string]any
	if err := json.Unmarshal([]byte(r.Meta), &meta); err != nil {
		return LoggedEntry{}, false, err
	}
	return LoggedEntry{Seq: int64(r.Seq), EventID: r.EventID.String(), Name: r.Name.String, Meta: meta}, true, nil
}

// ReopenDelegated stores a closed subtask running again in the workflow executionID, its last
// end and error cleared.
func (Runs) ReopenDelegated(ctx context.Context, s db.Session, taskID, executionID string, now time.Time) (bool, error) {
	id, err := parseUUID("task id", taskID)
	if err != nil {
		return false, err
	}
	n, err := New(s.Q()).ReopenDelegatedTask(ctx, ReopenDelegatedTaskParams{
		ExecutionID: executionID, Now: naive(now), ID: id, WorkspaceID: s.Workspace().ID(),
	})
	return n > 0, err
}
