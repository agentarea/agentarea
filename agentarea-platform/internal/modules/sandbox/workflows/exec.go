package workflows

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/otel/metric"
	"go.temporal.io/sdk/activity"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/durable"
	kobs "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/obs"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/sandboxcontract"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/warmpool"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/service"
)

// Plane runs one command in this process's sandbox runtime (plane.Plane.Exec).
type Plane interface {
	Exec(ctx context.Context, req sandboxcontract.ExecutionRequest) (*warmpool.ExecuteResponse, error)
}

// ExecDeps are what SandboxExec needs; app passes them in.
type ExecDeps struct {
	Plane Plane
	// Stage copies the run's project files into the task's inputs/project
	// (service.Workspaces.StageProject).
	Stage func(ctx context.Context, workspaceID, taskID, projectID string) error
	// Offload is what the model reads for content: content itself when short, else a
	// summary naming the task file that keeps it whole, as ExecuteTool keeps it.
	Offload func(ctx context.Context, req api.ExecRequest, activityID, content string) string
	// ToolCall begins recording the command as a tool call; done ends it.
	ToolCall func(ctx context.Context) (done func(ctx context.Context, success bool, err error))
	// HeartbeatThrottle is the worker's heartbeat throttle (durable.Config.HeartbeatThrottle).
	HeartbeatThrottle time.Duration
	Meter             metric.Meter
	Log               *slog.Logger
}

// ExecActivities is the sandbox queue's activity.
type ExecActivities struct {
	d           ExecDeps
	interrupted metric.Int64Counter
	beat        time.Duration
	// gap is the least time between two heartbeats, so the SDK sends each one when it is
	// recorded instead of holding it until its throttle interval ends.
	gap time.Duration
}

// heartbeatEvery is half the heartbeat timeout the agent workflow schedules SandboxExec with.
const heartbeatEvery = 15 * time.Second

// NewExecActivities builds SandboxExec over d.
func NewExecActivities(d ExecDeps) (*ExecActivities, error) {
	if d.Plane == nil || d.Stage == nil || d.Offload == nil || d.ToolCall == nil || d.Meter == nil || d.Log == nil {
		return nil, errors.New("sandbox exec needs the plane, staging, offload, tool metrics, a meter and a logger")
	}
	if d.HeartbeatThrottle <= 0 || d.HeartbeatThrottle >= heartbeatEvery/2 {
		return nil, fmt.Errorf("sandbox exec needs a heartbeat throttle shorter than %s, got %s", heartbeatEvery/2, d.HeartbeatThrottle)
	}
	interrupted, err := d.Meter.Int64Counter(kobs.SandboxExecInterrupted, metric.WithUnit("{command}"),
		metric.WithDescription("Sandbox commands interrupted after they started, answered without running them again."))
	if err != nil {
		return nil, fmt.Errorf("create sandbox exec instruments: %w", err)
	}
	return &ExecActivities{d: d, interrupted: interrupted, beat: heartbeatEvery, gap: d.HeartbeatThrottle + d.HeartbeatThrottle/4}, nil
}

// RegisterExec registers SandboxExec on w, the sandbox queue's worker.
func RegisterExec(w durable.Worker, a *ExecActivities) {
	w.RegisterActivity(durable.Activity{Name: api.ActivitySandboxExec, Kind: durable.KindData, Fn: a.SandboxExec})
}

// execMark is SandboxExec's heartbeat detail: Started once the runtime is about to hand the
// command to the sandbox (sandboxcontract.Start), so a retry knows it may have run.
type execMark struct {
	Started bool `json:"started"`
}

// SandboxExec runs a shell command once. A command that never started fails retryably as
// SandboxUnavailable, unless its sandbox was refused for a reason the agent is told; one interrupted after it started is answered as such, not run again.
func (a *ExecActivities) SandboxExec(ctx context.Context, req api.ExecRequest) (api.ExecResult, error) {
	info := activity.GetInfo(ctx)
	log := a.d.Log.With("workflow_id", info.WorkflowExecution.ID, "task_id", req.FilesTaskID,
		"activity_id", info.ActivityID, "attempt", info.Attempt)
	started := time.Now()
	done := a.d.ToolCall(ctx)
	out, err := a.exec(ctx, log, info, req)
	done(ctx, out.Success, err)
	if err != nil {
		return api.ExecResult{}, err
	}
	return api.ExecResult{
		Success: out.Success, Result: out.Result, Error: out.Error, ExitCode: out.ExitCode, Outcome: out.Outcome,
		Duration: time.Since(started), Attempt: int(info.Attempt),
	}, nil
}

func (a *ExecActivities) exec(ctx context.Context, log *slog.Logger, info activity.Info, req api.ExecRequest) (api.ToolOutcome, error) {
	if activity.HasHeartbeatDetails(ctx) {
		var mark execMark
		if err := activity.GetHeartbeatDetails(ctx, &mark); err != nil {
			return api.ToolOutcome{}, fmt.Errorf("read the sandbox command's heartbeat: %w", err)
		}
		if mark.Started {
			log.WarnContext(ctx, "a sandbox command was interrupted after it started; it is answered as interrupted, not run again")
			a.interrupted.Add(ctx, 1)
			return interrupted(), nil
		}
	}
	if strings.TrimSpace(req.Command) == "" {
		return service.ToolError("command must be a non-empty string"), nil
	}
	if req.TimeoutSeconds != nil && *req.TimeoutSeconds <= 0 {
		return service.ToolError("timeout_seconds must be positive when supplied"), nil
	}
	hb := &heartbeats{ctx: ctx, gap: a.gap, record: activity.RecordHeartbeat}
	stop := a.heartbeating(ctx, hb)
	defer stop()
	if err := a.d.Stage(ctx, req.WorkspaceID, req.FilesTaskID, req.ProjectID); err != nil {
		if ctx.Err() != nil {
			return api.ToolOutcome{}, ctx.Err()
		}
		log.ErrorContext(ctx, "failed to stage task workspace inputs", "error", err)
		return service.StageError(err), nil
	}
	create := sandboxcontract.ExecutionRequest{
		WorkflowID: info.WorkflowExecution.ID, TaskID: req.FilesTaskID, WorkspaceID: req.WorkspaceID,
		Command: warmpool.ExecuteRequest{CommandBody: req.Command},
	}
	if req.TimeoutSeconds != nil {
		create.Command.TimeoutSeconds = *req.TimeoutSeconds
	}
	res, err := a.d.Plane.Exec(sandboxcontract.WithStart(ctx, hb.start), create)
	started := hb.marked()
	if started && errors.Is(err, sandboxcontract.ErrNotStarted) {
		// The sandbox refused the command it was handed. A failed attempt flushes this
		// heartbeat, so the retry runs the command; were it lost, the retry answers interrupted.
		hb.unmark()
		started = false
	}
	var refused interface{ FailureReason() string }
	switch {
	case ctx.Err() != nil:
		return api.ToolOutcome{}, ctx.Err()
	case errors.As(err, &refused):
		return service.ToolError(refused.FailureReason()), nil
	case errors.Is(err, sandboxcontract.ErrInvalidExecution):
		return service.ToolError(err.Error()), nil
	case err != nil && !started:
		log.WarnContext(ctx, "the sandbox did not start the command", "cause", err.Error())
		return api.ToolOutcome{}, &durable.ApplicationError{
			Type: api.ErrTypeSandboxUnavailable, Message: api.ErrSandboxUnavailable.Error(),
			Details: []any{map[string]any{"service": "Sandbox"}}, Cause: err,
		}
	case err != nil:
		log.ErrorContext(ctx, "sandbox execution failed", "error", err)
		return service.ToolError("sandbox execution failed: " + err.Error()), nil
	}
	out := service.ShellOutcome(res.ExitCode, res.Stdout, res.Stderr)
	out.Result = a.d.Offload(ctx, req, info.ActivityID, out.Result)
	return out, nil
}

// interrupted is the answer to a command whose attempt died after it started.
func interrupted() api.ToolOutcome {
	msg := "the platform interrupted this command after it started; it may have partly run, " +
		"its exit code is unknown and its output was not captured. Check its effects before running it again"
	return api.ToolOutcome{Success: false, Result: "Error: " + msg, Error: msg, Outcome: "interrupted"}
}

// heartbeating heartbeats every a.beat until stop, called once, returns.
func (a *ExecActivities) heartbeating(ctx context.Context, hb *heartbeats) (stop func()) {
	done, exited := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(exited)
		t := time.NewTicker(a.beat)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case <-t.C:
				if hb.send(nil) != nil {
					return
				}
			}
		}
	}()
	return func() {
		close(done)
		<-exited
	}
}

// heartbeats records SandboxExec's marks, each at least gap after the one before. The SDK
// sends a heartbeat at once unless it sent one within its throttle interval; otherwise it
// holds it until that interval ends, and a process that dies meanwhile loses it. Spaced
// past the throttle, every mark is sent while it is recorded, so the started mark is on the
// server before the command runs.
type heartbeats struct {
	ctx    context.Context
	gap    time.Duration
	record func(ctx context.Context, details ...any)

	mu      sync.Mutex
	last    time.Time
	started bool
}

// start marks the command started: sandboxcontract.Start's hook.
func (h *heartbeats) start(context.Context) error {
	started := true
	return h.send(&started)
}

// unmark marks the command not started. It fails only once ctx ended, and the retry then
// answers the command as interrupted.
func (h *heartbeats) unmark() {
	started := false
	_ = h.send(&started)
}

func (h *heartbeats) marked() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.started
}

// send records the mark, set to *started first when given. It records nothing and fails
// when ctx ends while it waits out the gap.
func (h *heartbeats) send(started *bool) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if wait := time.Until(h.last.Add(h.gap)); !h.last.IsZero() && wait > 0 {
		t := time.NewTimer(wait)
		select {
		case <-h.ctx.Done():
			t.Stop()
			return h.ctx.Err()
		case <-t.C:
		}
	}
	if started != nil {
		h.started = *started
	}
	h.record(h.ctx, execMark{Started: h.started})
	h.last = time.Now()
	return nil
}
