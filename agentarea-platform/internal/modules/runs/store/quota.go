package store

import (
	"context"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
)

// QuotaUse is one task start a task limit counts.
type QuotaUse struct {
	RuleID      string
	Owner       string
	ExecutionID string
	TaskID      string
	Since       time.Time
	Max         int64
}

// UseQuota counts the start against the limit unless the owner's count since
// u.Since is already u.Max; a start already counted (the same execution) is
// counted once. It locks the owner's count for the transaction, so two starts
// at once cannot both take the last one. used is the count with this start.
func (Runs) UseQuota(ctx context.Context, s db.Session, u QuotaUse, now time.Time) (used int64, ok bool, err error) {
	q := s.Q()
	ws := s.Workspace().ID()
	if _, err := q.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1 || '/' || $2 || '/' || $3, 0))`, ws, u.RuleID, u.Owner); err != nil {
		return 0, false, err
	}
	var counted bool
	if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM task_quota_uses WHERE rule_id = $1 AND execution_id = $2)`,
		u.RuleID, u.ExecutionID).Scan(&counted); err != nil {
		return 0, false, err
	}
	if err := q.QueryRow(ctx, `SELECT count(*) FROM task_quota_uses
		WHERE workspace_id = $1 AND rule_id = $2 AND owner = $3 AND created_at >= $4`,
		ws, u.RuleID, u.Owner, u.Since).Scan(&used); err != nil {
		return 0, false, err
	}
	if counted {
		return used, true, nil
	}
	if used >= u.Max {
		return used, false, nil
	}
	if _, err := q.Exec(ctx, `INSERT INTO task_quota_uses (workspace_id, rule_id, owner, execution_id, task_id, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)`, ws, u.RuleID, u.Owner, u.ExecutionID, u.TaskID, now); err != nil {
		return 0, false, err
	}
	return used + 1, true, nil
}
