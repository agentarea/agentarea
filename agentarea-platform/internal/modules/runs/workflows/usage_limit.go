package workflows

import (
	"encoding/json"
	"fmt"
	"time"

	"go.temporal.io/sdk/workflow"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
)

// versionUsageLimitWait: a model call refused over the provider account's usage
// limit waits until the limit resets; before it the run failed.
const versionUsageLimitWait = "usage-limit-wait"

// usageLimitShortestWait keeps a limit that claims to have reset already from
// turning into a loop of refused calls.
const usageLimitShortestWait = time.Minute

const usageLimitService = "The model provider"

// usageLimitReset is when the usage limit that refused a model call lifts.
func usageLimitReset(err error) (time.Time, bool) {
	f := llmFailure(err)
	if f == nil || f["cause"] != "usage_limit" {
		return time.Time{}, false
	}
	var at int64
	switch v := f["resets_at"].(type) {
	case float64:
		at = int64(v)
	case int64:
		at = v
	case json.Number:
		at, _ = v.Int64()
	}
	if at <= 0 {
		return time.Time{}, false
	}
	return time.Unix(at, 0).UTC(), true
}

// modelThroughUsageLimit runs a model activity; a usage limit that refuses it
// is waited out until it resets and the call made again.
func (r *agentRun) modelThroughUsageLimit(ctx workflow.Context, name string, req, out any) error {
	var since *time.Time
	for {
		err := r.modelActivity(ctx, name, req, out)
		if err == nil {
			return nil
		}
		resetsAt, limited := usageLimitReset(err)
		if !limited || isCancellation(err) || ctx.Err() != nil ||
			workflow.GetVersion(ctx, versionUsageLimitWait, workflow.DefaultVersion, 1) == workflow.DefaultVersion {
			return err
		}
		if since == nil {
			since = ptr(workflow.Now(ctx))
		}
		waited, werr := r.waitOutUsageLimit(ctx, *since, resetsAt)
		if werr != nil {
			return werr
		}
		if !waited {
			return err
		}
	}
}

// waitOutUsageLimit holds the run, refused since since, until the usage limit
// resets at resetsAt. A limit that resets past the run's outage deadline or its
// hard cap is not waited for: false, and the caller reports the failure.
func (r *agentRun) waitOutUsageLimit(ctx workflow.Context, since, resetsAt time.Time) (bool, error) {
	giveUp := since.Add(r.outageWait().Deadline)
	if hc := r.hardCap(ctx); hc != nil && hc.Before(giveUp) {
		giveUp = *hc
	}
	if resetsAt.After(giveUp) {
		return false, nil
	}
	now := workflow.Now(ctx)
	delay := max(resetsAt.Sub(now), usageLimitShortestWait)
	resume := resetsAt.Format(time.RFC3339)
	r.waitingForOutage = true
	r.outageServiceName = usageLimitService
	r.outageSince = now
	r.outageReason = fmt.Sprintf("The model provider account's usage limit is reached; the run goes on on its own at %s", resume)
	r.status = StatusWaitingForInfra
	r.emit(ctx, domain.EventTaskAwaitingInfra, map[string]any{
		"service": usageLimitService, "reason": "usage_limit", "message": r.outageReason,
		"resume_at": resume, "retry_in_seconds": int64(delay.Seconds()), "iteration": r.iteration,
	})
	if err := r.persistStatus(ctx, TaskStatus{Status: StatusWaitingForInfra, ErrorMessage: r.outageReason}); err != nil {
		return false, err
	}
	if _, err := r.holdBetweenTries(ctx, delay); err != nil {
		return false, err
	}
	waited := workflow.Now(ctx).Sub(r.outageSince)
	r.clearOutageWait()
	return true, r.leaveOutageWait(ctx, usageLimitService, waited, "")
}
