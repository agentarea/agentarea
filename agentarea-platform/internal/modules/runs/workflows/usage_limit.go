package workflows

import (
	"encoding/json"
	"fmt"
	"time"

	"go.temporal.io/sdk/workflow"

	modelsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/models/api"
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

// versionModelOutageWait: a run waits out a provider that is down, or that is
// out of the platform's credits; before it the run failed once the retries ran out.
const versionModelOutageWait = "model-outage-wait"

// modelOutage is a failed model call that succeeds later with nothing changed
// in the run: the provider is down or over its rate, or the platform's own
// account ran out of credits, which its operators top up. A workspace's own
// account does not: only its owner can.
func (r *agentRun) modelOutage(ctx workflow.Context) func(error) bool {
	return func(err error) bool {
		switch failureCause(err) {
		case "provider_unavailable", "rate_limited":
			if !isOutage(err) {
				return false
			}
		case "provider_out_of_credits":
			if r.cfg.Model.ManagedBy != modelsapi.ManagedByPlatform {
				return false
			}
		default:
			return false
		}
		return workflow.GetVersion(ctx, versionModelOutageWait, workflow.DefaultVersion, 1) != workflow.DefaultVersion
	}
}

// modelThroughOutage runs a model activity and waits out an outage of its provider.
func (r *agentRun) modelThroughOutage(ctx workflow.Context, name string, req, out any) error {
	return r.throughOutage(ctx, "calling the model", r.modelOutage(ctx), func(time.Duration, bool) error {
		return r.modelActivity(ctx, name, req, out)
	})
}

// modelThroughUsageLimit runs a model activity; a usage limit that refuses it
// is waited out until it resets and the call made again.
func (r *agentRun) modelThroughUsageLimit(ctx workflow.Context, name string, req, out any) error {
	var since *time.Time
	for {
		err := r.modelThroughOutage(ctx, name, req, out)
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
