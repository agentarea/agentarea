package workflows

import (
	"errors"
	"fmt"
	"hash/fnv"
	"time"

	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
)

// Outage wait timings (outage.py).
const (
	outageInitialInterval = 2 * time.Second
	outageMaxInterval     = time.Minute
	outageTryAttempts     = 3
	outageLastTry         = time.Minute
	outageActivityTimeout = 5 * time.Minute
)

// A wait for room ends when some task does, not when an operator acts, so it
// tries often; after capacityQuickTries it slows, to keep the history short.
const (
	capacityQuickDelay = 30 * time.Second
	capacityQuickTries = 40
	capacitySlowDelay  = 2 * time.Minute
)

// noCapacity is a wait that ends when there is room.
func noCapacity(err error) bool {
	for _, d := range errorDetails(err) {
		if full, _ := d["no_capacity"].(bool); full {
			return true
		}
	}
	return false
}

// spread sets apart the tries of runs that wait for the same room, by up to
// a third and the same way on every replay.
func spread(d time.Duration, runID string) time.Duration {
	h := fnv.New32a()
	_, _ = h.Write([]byte(runID))
	return d + d*time.Duration(h.Sum32()%100)/300
}

// outageDelay is how long to wait after the try that failed with err.
func outageDelay(backoff []time.Duration, tries int, err error) time.Duration {
	if noCapacity(err) {
		if tries < capacityQuickTries {
			return capacityQuickDelay
		}
		return capacitySlowDelay
	}
	return backoff[min(tries, len(backoff)-1)]
}

// legacyOutageWait is the wait of a run whose configuration recorded none.
func legacyOutageWait() api.OutageWait {
	return api.OutageWait{
		RetryWindow: 5 * time.Minute,
		Backoff:     []time.Duration{time.Minute, 5 * time.Minute, 10 * time.Minute},
		Deadline:    24 * time.Hour,
	}
}

func (r *agentRun) outageWait() api.OutageWait {
	w := r.cfg.OutageWait
	if w.RetryWindow <= 0 || len(w.Backoff) == 0 || w.Deadline <= 0 {
		return legacyOutageWait()
	}
	return w
}

// isOutage: an activity gave up on a retryable failure, its retries ran out, not its case.
func isOutage(err error) bool {
	a, ok := errors.AsType[*temporal.ActivityError](err)
	if !ok {
		return false
	}
	switch a.RetryState() {
	case enumspb.RETRY_STATE_TIMEOUT, enumspb.RETRY_STATE_MAXIMUM_ATTEMPTS_REACHED:
		return true
	case enumspb.RETRY_STATE_UNSPECIFIED:
		// The test server reports no retry state for a retryable failure whose retries ran out.
		app := appErr(err)
		return app != nil && !app.NonRetryable()
	case enumspb.RETRY_STATE_IN_PROGRESS, enumspb.RETRY_STATE_NON_RETRYABLE_FAILURE, enumspb.RETRY_STATE_RETRY_POLICY_NOT_SET,
		enumspb.RETRY_STATE_INTERNAL_SERVER_ERROR, enumspb.RETRY_STATE_CANCEL_REQUESTED:
		return false
	default:
		return false
	}
}

// outageService is the service the activity named as unreachable.
func outageService(err error) string {
	if llmFailure(err) != nil {
		return usageLimitService
	}
	for _, d := range errorDetails(err) {
		if s, ok := d["service"].(string); ok {
			return s
		}
	}
	return "A service"
}

// outageCause is why the service failed, a provider's own words left to the log.
func outageCause(err error) string {
	if m, _ := llmFailure(err)["message"].(string); m != "" {
		return m
	}
	return causeText(err)
}

func span(d time.Duration) string {
	s := int64(d.Seconds())
	switch {
	case s%3600 == 0:
		return fmt.Sprintf("%d h", s/3600)
	case s%60 == 0:
		return fmt.Sprintf("%d min", s/60)
	}
	return fmt.Sprintf("%d s", s)
}

// executeThroughOutage runs an activity, waiting out an outage of the service
// it calls (_execute_through_outage). what says what the run is doing.
func (r *agentRun) executeThroughOutage(ctx workflow.Context, activity string, in, out any, what string, heartbeat time.Duration) error {
	wait := r.outageWait()
	return r.throughOutage(ctx, what, isOutage, func(window time.Duration, retrying bool) error {
		policy := &temporal.RetryPolicy{InitialInterval: outageInitialInterval, BackoffCoefficient: 2, MaximumInterval: outageMaxInterval}
		if retrying {
			policy = &temporal.RetryPolicy{InitialInterval: time.Second, BackoffCoefficient: 2, MaximumAttempts: outageTryAttempts}
		}
		actx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
			StartToCloseTimeout: min(outageActivityTimeout, wait.RetryWindow, window), ScheduleToCloseTimeout: window,
			HeartbeatTimeout: heartbeat, RetryPolicy: policy,
		})
		return workflow.ExecuteActivity(actx, activity, in).Get(ctx, out)
	})
}

// throughOutage runs try until it succeeds or fails other than by an outage, as
// outage tells them apart, and waits the outage out between tries. A try gets
// the window left before the run gives up. A final failure reaches the caller
// as try's error; a run that waited too long gets a non-retryable
// DependencyUnavailable that is no ActivityError. Calls running side by side
// share one wait: the first to fail enters it, the last to finish leaves it.
func (r *agentRun) throughOutage(ctx workflow.Context, what string, outage func(error) bool, try func(window time.Duration, retrying bool) error) error {
	joined := false
	err := r.retryThroughOutage(ctx, what, outage, try, &joined)
	if !joined {
		return err
	}
	r.outageWaiters--
	if r.outageWaiters > 0 {
		return err
	}
	waited := workflow.Now(ctx).Sub(r.outageSince)
	service := r.outageServiceName
	if service == "" {
		service = "A service"
	}
	r.clearOutageWait()
	if err == nil {
		if lerr := r.leaveOutageWait(ctx, service, waited, ""); lerr != nil {
			return lerr
		}
		return nil
	}
	stopped := isCancellation(err) || ctx.Err() != nil
	_, wrapped := errors.AsType[*temporal.ActivityError](err)
	gaveUp := !wrapped && (appErrorType(err) == ErrDependencyUnavailable || appErrorType(err) == ErrModelUnavailable)
	if !stopped && !gaveUp {
		if lerr := r.leaveOutageWait(ctx, service, waited, outageCause(err)); lerr != nil {
			return lerr
		}
	}
	return err
}

func (r *agentRun) retryThroughOutage(ctx workflow.Context, what string, outage func(error) bool, try func(time.Duration, bool) error, joined *bool) error {
	wait := r.outageWait()
	window := wait.RetryWindow
	var deadlineAt *time.Time
	hardCap := r.hardCap(ctx)
	var paused time.Duration
	tries := 0
	giveUpAt := func() time.Time {
		if hardCap != nil && hardCap.Before(*deadlineAt) {
			return *hardCap
		}
		return *deadlineAt
	}
	for {
		err := try(window, tries > 0)
		if err == nil {
			return nil
		}
		if isCancellation(err) || ctx.Err() != nil || !outage(err) {
			return err
		}
		reason := outageCause(err)
		now := workflow.Now(ctx)
		if deadlineAt == nil {
			deadlineAt = ptr(now.Add(wait.Deadline))
			*joined = true
			if eerr := r.enterOutageWait(ctx, outageService(err), what, err, wait); eerr != nil {
				return eerr
			}
		}
		if !now.Before(giveUpAt()) {
			return r.gaveUp(what, reason, now, paused, err)
		}
		next := outageDelay(wait.Backoff, tries, err)
		if noCapacity(err) {
			next = spread(next, workflow.GetInfo(ctx).WorkflowExecution.RunID)
		}
		delay := min(next, giveUpAt().Sub(now))
		tries++
		held, herr := r.holdBetweenTries(ctx, delay)
		if herr != nil {
			return herr
		}
		paused += held
		deadlineAt = ptr(deadlineAt.Add(held))
		now = workflow.Now(ctx)
		if now.After(giveUpAt()) && (held <= 0 || (hardCap != nil && !now.Before(*hardCap))) {
			return r.gaveUp(what, reason, now, paused, err)
		}
		window = max(giveUpAt().Sub(now), outageLastTry)
	}
}

func (r *agentRun) gaveUp(what, reason string, now time.Time, paused time.Duration, cause error) error {
	waited := now.Sub(r.outageSince) - paused
	service := r.outageServiceName
	if service == "" {
		service = "A service"
	}
	text := fmt.Sprintf("%s stayed unreachable for %s while %s: %s", service, span(waited), what, reason)
	if f := llmFailure(cause); f != nil {
		return temporal.NewNonRetryableApplicationError(text, ErrModelUnavailable, nil, map[string]any{"llm_failure": f})
	}
	return nonRetryable(text, ErrDependencyUnavailable)
}

// holdBetweenTries sleeps delay, or less on a resume; never retries while
// paused. It returns the time paused.
func (r *agentRun) holdBetweenTries(ctx workflow.Context, delay time.Duration) (time.Duration, error) {
	asked := r.retryOutageAsked
	if _, err := workflow.AwaitWithTimeout(ctx, delay, func() bool { return r.retryOutageAsked != asked && !r.paused }); err != nil {
		return 0, err
	}
	if !r.paused {
		return 0, nil
	}
	pausedAt := workflow.Now(ctx)
	if err := workflow.Await(ctx, func() bool { return !r.paused }); err != nil {
		return 0, err
	}
	return workflow.Now(ctx).Sub(pausedAt), nil
}

func (r *agentRun) clearOutageWait() {
	r.waitingForOutage = false
	r.outageReason = ""
	r.outageServiceName = ""
	r.outageSince = time.Time{}
}

func (r *agentRun) enterOutageWait(ctx workflow.Context, service, what string, cause error, wait api.OutageWait) error {
	r.outageWaiters++
	if r.outageWaiters > 1 {
		return nil
	}
	r.waitingForOutage = true
	r.outageServiceName = service
	r.outageSince = workflow.Now(ctx)
	reason, state := outageCause(cause), "is unreachable"
	switch {
	case noCapacity(cause):
		state = "has no room to start"
	case llmFailure(cause) != nil:
		state = "takes no calls"
	}
	r.outageReason = fmt.Sprintf("%s %s while %s; the run retries on its own: %s", service, state, what, reason)
	r.status = StatusWaitingForInfra
	r.emit(ctx, domain.EventTaskAwaitingInfra, map[string]any{
		"service": service, "reason": reason, "message": r.outageReason,
		"retry_in_seconds": int64(outageDelay(wait.Backoff, 0, cause).Seconds()), "deadline_seconds": int64(wait.Deadline.Seconds()),
		"iteration": r.iteration,
	})
	return r.persistStatus(ctx, TaskStatus{Status: StatusWaitingForInfra, ErrorMessage: r.outageReason})
}

// leaveOutageWait: the service answered, with the result or with a final error the caller handles.
func (r *agentRun) leaveOutageWait(ctx workflow.Context, service string, waited time.Duration, failure string) error {
	r.status = StatusExecuting
	data := map[string]any{"service": service, "waited_seconds": int64(waited.Seconds())}
	if failure != "" {
		data["error"] = failure
	}
	data["iteration"] = r.iteration
	r.emit(ctx, domain.EventTaskInfraRecovered, data)
	return r.persistStatus(ctx, r.statusOnly("running"))
}
