package sandboxrunner

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	redis "github.com/redis/go-redis/v9"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/config"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/sandboxcontract"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/sandboxcontrol"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/sandboxplacement"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/warmpool"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/workspace"
)

// SandboxExecutor runs a sandbox script on whatever data plane the backend owns:
// a Kubernetes warm pod (k8s backend) or the sandbox-executor container (docker
// backend). The runner is the control plane and never executes code itself — it
// always delegates across this boundary. It aliases sandboxplacement.Executor so
// existing call sites keep working while placement owns the "which sandbox" seam.
type SandboxExecutor = sandboxplacement.Executor

// workspaceRepository offloads command output to content-addressed object
// storage so only bounded refs travel through Redis. It is optional: when no
// bucket is configured the runner drops the bodies and emits no refs.
type workspaceRepository interface {
	PutExecutionOutput(ctx context.Context, workspaceID, taskID, executionID, stream string, content []byte) (workspace.Entry, error)
}

type Config struct {
	RequestStream string
	EventStream   string
	Group         string
	Consumer      string
	Block         time.Duration
	// Most executions one runner holds at once; it reads no more than it can start.
	Concurrency int
	// How long a stopping runner lets its executions finish before it cancels
	// them and records them failed.
	Drain          time.Duration
	PendingIdle    time.Duration
	ReclaimEvery   time.Duration
	HeartbeatEvery time.Duration
	// How often a running command's record is read for a cancel request.
	CancelPollEvery time.Duration
}

// errExecutionCancelled is a command stopped because its caller cancelled it.
var errExecutionCancelled = errors.New("execution cancelled by its caller")

// errRunnerStopped is a command cut off because its runner stopped and the
// command outlived the drain.
var errRunnerStopped = errors.New("the sandbox runner stopped while the command ran")

// settleTimeout bounds writing an execution's outcome after its runner stopped.
const settleTimeout = 10 * time.Second

type Runner struct {
	cfg                 Config
	store               *sandboxcontrol.RedisStore
	service             *sandboxcontrol.Service
	placer              sandboxplacement.Placer
	logger              *slog.Logger
	workspaceRepository workspaceRepository
	// Stream messages this runner is handling, so a reclaim pass never takes
	// one of its own live executions for an abandoned one.
	handling sync.Map
}

// New builds a Runner that places every execution on a single "default" data
// plane. It is the convenience constructor for single-backend deployments and
// tests; use NewWithPlacer to register multiple region/isolation-scoped targets.
func New(cfg Config, store *sandboxcontrol.RedisStore, executor SandboxExecutor, logger *slog.Logger) *Runner {
	placer, err := sandboxplacement.NewRegistry(sandboxplacement.Target{
		Executor:     executor,
		Capabilities: sandboxplacement.Capabilities{Name: "default"},
	})
	if err != nil {
		// A single named target only fails when the executor is nil, which is a
		// programming error at the call site. Fail loudly rather than run blind.
		panic(fmt.Sprintf("sandboxrunner.New: invalid default placement target: %v", err))
	}
	return NewWithPlacer(cfg, store, placer, logger)
}

// NewWithPlacer builds a Runner that resolves the data plane per execution
// through the given Placer. This is the composition-root constructor: it lets
// the control plane route tasks to different sandboxes by placement rules.
func NewWithPlacer(cfg Config, store *sandboxcontrol.RedisStore, placer sandboxplacement.Placer, logger *slog.Logger) *Runner {
	if cfg.RequestStream == "" {
		cfg.RequestStream = sandboxcontrol.DefaultExecutionRequestStream
	}
	if cfg.EventStream == "" {
		cfg.EventStream = sandboxcontrol.DefaultExecutionEventStream
	}
	if cfg.Group == "" {
		cfg.Group = "agentarea-sandbox-runners"
	}
	if cfg.Consumer == "" {
		cfg.Consumer = defaultConsumerName()
	}
	if cfg.Block <= 0 {
		cfg.Block = 5 * time.Second
	}
	if cfg.Concurrency <= 0 {
		cfg.Concurrency = 1
	}
	if cfg.Drain <= 0 {
		cfg.Drain = 20 * time.Second
	}
	if cfg.PendingIdle <= 0 {
		cfg.PendingIdle = 2 * time.Minute
	}
	if cfg.ReclaimEvery <= 0 {
		cfg.ReclaimEvery = 15 * time.Second
	}
	if cfg.HeartbeatEvery <= 0 {
		cfg.HeartbeatEvery = 30 * time.Second
	}
	if cfg.CancelPollEvery <= 0 {
		cfg.CancelPollEvery = time.Second
	}
	service, err := sandboxcontrol.NewService(store, store.ExecutionPolicy())
	if err != nil {
		panic(fmt.Sprintf("invalid sandbox execution policy: %v", err))
	}
	runner := &Runner{
		cfg:     cfg,
		store:   store,
		service: service,
		placer:  placer,
		logger:  logger,
	}
	return runner
}

func NewWithWorkspaceRepository(cfg Config, store *sandboxcontrol.RedisStore, executor SandboxExecutor, logger *slog.Logger, repository *workspace.Repository) *Runner {
	runner := New(cfg, store, executor, logger)
	runner.workspaceRepository = repository
	return runner
}

func NewWithPlacerAndWorkspaceRepository(
	cfg Config,
	store *sandboxcontrol.RedisStore,
	placer sandboxplacement.Placer,
	logger *slog.Logger,
	repository workspaceRepository,
) *Runner {
	runner := NewWithPlacer(cfg, store, placer, logger)
	runner.workspaceRepository = repository
	return runner
}

func (r *Runner) Run(ctx context.Context) error {
	if err := r.ensureConsumerGroup(ctx); err != nil {
		return err
	}
	r.logger.Info("sandbox runner started",
		slog.String("stream", r.cfg.RequestStream),
		slog.String("group", r.cfg.Group),
		slog.String("consumer", r.cfg.Consumer))

	// Executions outlive ctx: a stopping runner stops reading and gives them
	// the drain to finish, then cancels the rest, which are recorded failed
	// instead of left running for another runner to give up on.
	work, stopWork := context.WithCancelCause(context.WithoutCancel(ctx))
	defer stopWork(nil)
	// Only this loop takes a slot and a finished execution only frees one, so
	// the free count read here can only grow before the messages are started.
	slots := make(chan struct{}, r.cfg.Concurrency)
	var inflight sync.WaitGroup
	defer r.drain(&inflight, stopWork)
	start := func(message redis.XMessage) {
		slots <- struct{}{}
		inflight.Add(1)
		r.handling.Store(message.ID, struct{}{})
		go func() {
			defer func() { r.handling.Delete(message.ID); <-slots; inflight.Done() }()
			if err := r.handleMessage(work, message); err != nil {
				r.logger.Error("sandbox execution message failed",
					slog.String("message_id", message.ID),
					slog.String("error", err.Error()))
			}
		}()
	}

	nextReclaim := time.Now()
	for {
		select {
		case slots <- struct{}{}:
			<-slots
		case <-ctx.Done():
			return ctx.Err()
		}
		free := int64(cap(slots) - len(slots))

		if !time.Now().Before(nextReclaim) {
			messages, err := r.claimPending(ctx, free)
			if err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				r.logger.Error("sandbox runner pending recovery failed", slog.String("error", err.Error()))
			}
			for _, message := range messages {
				r.logger.Info("sandbox execution pending message reclaimed",
					slog.String("message_id", message.ID),
					slog.String("consumer", r.cfg.Consumer))
				start(message)
			}
			nextReclaim = time.Now().Add(r.cfg.ReclaimEvery)
			if free = int64(cap(slots) - len(slots)); free == 0 {
				continue
			}
		}

		block := r.cfg.Block
		if untilReclaim := time.Until(nextReclaim); untilReclaim > 0 && untilReclaim < block {
			block = untilReclaim
		}
		streams, err := r.store.RedisClient().XReadGroup(ctx, &redis.XReadGroupArgs{
			Group:    r.cfg.Group,
			Consumer: r.cfg.Consumer,
			Streams:  []string{r.cfg.RequestStream, ">"},
			Count:    free,
			Block:    block,
		}).Result()
		if errors.Is(err, redis.Nil) {
			continue
		}
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if isNoGroupError(err) {
				r.logger.Warn("sandbox runner consumer group missing; recreating",
					slog.String("stream", r.cfg.RequestStream),
					slog.String("group", r.cfg.Group),
					slog.String("error", err.Error()))
				if groupErr := r.ensureConsumerGroup(ctx); groupErr != nil {
					r.logger.Error("sandbox runner consumer group recreate failed",
						slog.String("error", groupErr.Error()))
					pause(ctx, time.Second)
				}
				continue
			}
			r.logger.Error("sandbox runner read failed", slog.String("error", err.Error()))
			pause(ctx, time.Second)
			continue
		}

		for _, stream := range streams {
			for _, message := range stream.Messages {
				start(message)
			}
		}
	}
}

// drain waits for the running executions, cancelling those still running
// after the drain.
func (r *Runner) drain(inflight *sync.WaitGroup, stop context.CancelCauseFunc) {
	done := make(chan struct{})
	go func() { inflight.Wait(); close(done) }()
	timer := time.NewTimer(r.cfg.Drain)
	defer timer.Stop()
	select {
	case <-done:
		return
	case <-timer.C:
	}
	r.logger.Warn("sandbox runner stopping; cancelling the executions still running",
		slog.Duration("drain", r.cfg.Drain))
	stop(errRunnerStopped)
	<-done
}

// pause waits d or until ctx ends, whichever comes first.
func pause(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}

func (r *Runner) ensureConsumerGroup(ctx context.Context) error {
	err := r.store.RedisClient().XGroupCreateMkStream(ctx, r.cfg.RequestStream, r.cfg.Group, "0").Err()
	if err == nil || strings.Contains(err.Error(), "BUSYGROUP") {
		return nil
	}
	return fmt.Errorf("create sandbox runner consumer group: %w", err)
}

func isNoGroupError(err error) bool {
	return err != nil && strings.Contains(err.Error(), "NOGROUP")
}

func (r *Runner) handleMessage(ctx context.Context, message redis.XMessage) error {
	stopHeartbeat := r.startPendingHeartbeat(ctx, message.ID)
	defer stopHeartbeat()

	payload, err := eventPayload(message)
	if err != nil {
		return err
	}
	eventRecord, err := sandboxcontrol.ExecutionFromCloudEvent([]byte(payload))
	if err != nil {
		return err
	}
	record, err := r.service.GetExecution(ctx, eventRecord.ID)
	if err != nil {
		return err
	}
	if isTerminalStatus(record.Status) {
		return r.ack(ctx, message.ID)
	}
	if record.Status == sandboxcontrol.ExecutionStatusQueued {
		r.logger.Info("sandbox execution claimed",
			slog.String("execution_id", record.ID),
			slog.String("workflow_id", record.WorkflowID),
			slog.String("message_id", message.ID))
		record, err = r.service.ApplyExecutionEvent(ctx, record.ID, sandboxcontrol.ExecutionEventRequest{
			EventType: sandboxcontrol.EventTypeExecutionClaimed,
			Metadata: map[string]string{
				"runner_consumer": r.cfg.Consumer,
			},
		})
		if err != nil {
			return err
		}
	}
	if record.Status == sandboxcontrol.ExecutionStatusRunning {
		return r.recoverRunningExecution(ctx, message.ID, record)
	}
	if record.Status != sandboxcontrol.ExecutionStatusClaimed {
		return r.failAndAck(ctx, message.ID, record, "execution has an invalid non-terminal state; refusing to run")
	}

	result, outputRefs, execErr := r.execute(ctx, record)
	if errors.Is(context.Cause(ctx), errRunnerStopped) && execErr != nil {
		execErr = errors.Join(errRunnerStopped, execErr)
	}
	// The outcome is written even when the runner is stopping.
	ctx, cancelSettle := context.WithTimeout(context.WithoutCancel(ctx), settleTimeout)
	defer cancelSettle()
	if errors.Is(execErr, errExecutionCancelled) {
		r.logger.Info("sandbox execution cancelled by its caller",
			slog.String("execution_id", record.ID),
			slog.String("workflow_id", record.WorkflowID))
		if _, err := r.service.ApplyExecutionEvent(ctx, record.ID, sandboxcontrol.ExecutionEventRequest{
			EventType: sandboxcontrol.EventTypeExecutionCancelled,
			Error:     "the caller stopped the execution while it ran",
			Metadata: map[string]string{
				"runner_consumer": r.cfg.Consumer,
			},
		}); err != nil {
			return fmt.Errorf("execution cancelled; additionally failed to mark cancelled: %w", err)
		}
		return r.ack(ctx, message.ID)
	}
	if execErr != nil {
		r.logger.Error("sandbox execution failed",
			slog.String("execution_id", record.ID),
			slog.String("workflow_id", record.WorkflowID),
			slog.String("error", execErr.Error()))
		metadata := map[string]string{"runner_consumer": r.cfg.Consumer}
		if errors.Is(execErr, sandboxcontract.ErrNotStarted) {
			metadata["runner_phase"] = sandboxcontract.RunnerPhaseNotStarted
		}
		_, markErr := r.service.ApplyExecutionEvent(ctx, record.ID, sandboxcontrol.ExecutionEventRequest{
			EventType: sandboxcontrol.EventTypeExecutionFailed,
			Error:     execErr.Error(),
			Metadata:  metadata,
		})
		if markErr != nil {
			return fmt.Errorf("execution failed: %v; additionally failed to mark failed: %w", execErr, markErr) //nolint:errorlint // one identity; the cause is detail
		}
		return r.ack(ctx, message.ID)
	}

	_, err = r.service.ApplyExecutionEvent(ctx, record.ID, sandboxcontrol.ExecutionEventRequest{
		EventType:  sandboxcontrol.EventTypeExecutionCompleted,
		OutputRefs: outputRefs,
		Result:     result,
		Metadata: map[string]string{
			"runner_consumer": r.cfg.Consumer,
		},
	})
	if err != nil {
		return err
	}
	r.logger.Info("sandbox execution completed",
		slog.String("execution_id", record.ID),
		slog.String("workflow_id", record.WorkflowID),
		slog.Int("exit_code", result.ExitCode),
		slog.Int64("execution_time_ms", result.ExecutionTimeMs))
	return r.ack(ctx, message.ID)
}

func (r *Runner) execute(ctx context.Context, record *sandboxcontrol.ExecutionRecord) (*warmpool.ExecuteResponse, []workspace.Entry, error) {
	started, err := r.service.ApplyExecutionEvent(ctx, record.ID, sandboxcontrol.ExecutionEventRequest{
		EventType: sandboxcontrol.EventTypeExecutionStarted,
		Metadata: map[string]string{
			"runner_consumer": r.cfg.Consumer,
		},
	})
	if err != nil {
		return nil, nil, err
	}
	if started.ExecutionExpiresAt == nil {
		return nil, nil, fmt.Errorf("running sandbox execution has no server deadline")
	}
	executionCtx, cancelExecution := context.WithDeadline(ctx, *started.ExecutionExpiresAt)
	defer cancelExecution()
	stopWatching, cancelRequested := r.watchCancelRequest(executionCtx, record.ID, cancelExecution)
	defer stopWatching()

	req := record.Command
	req.TaskID = record.TaskID
	req.WorkspaceID = record.WorkspaceID
	if req.WorkflowID == "" {
		req.WorkflowID = record.WorkflowID
	}
	if req.WorkflowID == "" {
		req.WorkflowID = record.ID
	}

	// Placement is a control-plane decision: the record's runtime selector says
	// where the task MAY run (e.g. a region), and the placer resolves that to a
	// concrete data plane. Refusing to run is correct when no target qualifies —
	// we never silently fall back to the wrong sandbox.
	target, err := r.placer.Select(executionCtx, sandboxplacement.Constraints{
		Region: record.Runtime.Region,
	})
	if err != nil {
		return nil, nil, err
	}
	r.logger.Info("sandbox execution placed",
		slog.String("execution_id", record.ID),
		slog.String("sandbox_target", target.Capabilities.Name),
		slog.String("sandbox_region", target.Capabilities.Region))

	result, err := target.Executor.ExecuteSandbox(executionCtx, req)
	if err != nil {
		if cancelRequested() {
			return nil, nil, errors.Join(errExecutionCancelled, err)
		}
		return nil, nil, err
	}

	// Command output never travels inline through Redis. When object storage is
	// configured each stream is persisted as an immutable, content-addressed
	// ref; without a bucket the bodies are dropped and no refs are emitted.
	stdout, stderr := result.Stdout, result.Stderr
	result.Stdout = ""
	result.Stderr = ""
	if r.workspaceRepository == nil {
		return result, nil, nil
	}
	stdoutRef, err := r.workspaceRepository.PutExecutionOutput(executionCtx, record.WorkspaceID, record.TaskID, record.ID, "stdout", []byte(stdout))
	if err != nil {
		return nil, nil, fmt.Errorf("persist stdout: %w", err)
	}
	stderrRef, err := r.workspaceRepository.PutExecutionOutput(executionCtx, record.WorkspaceID, record.TaskID, record.ID, "stderr", []byte(stderr))
	if err != nil {
		return nil, nil, fmt.Errorf("persist stderr: %w", err)
	}
	result.StdoutRef = &stdoutRef
	result.StderrRef = &stderrRef
	return result, []workspace.Entry{stdoutRef, stderrRef}, nil
}

// watchCancelRequest cancels a running command's context once its caller asks
// to stop it. The data plane ends the command when that context ends, so a
// stopped run does not leave its command running. requested reports whether
// the context was cancelled for that reason.
func (r *Runner) watchCancelRequest(ctx context.Context, executionID string, cancel context.CancelFunc) (stop func(), requested func() bool) {
	var cancelled atomic.Bool
	watchCtx, stopWatch := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(r.cfg.CancelPollEvery)
		defer ticker.Stop()
		for {
			select {
			case <-watchCtx.Done():
				return
			case <-ticker.C:
				record, err := r.service.GetExecution(watchCtx, executionID)
				if err != nil {
					if watchCtx.Err() == nil {
						r.logger.Warn("sandbox execution cancel check failed",
							slog.String("execution_id", executionID),
							slog.String("error", err.Error()))
					}
					continue
				}
				if record.CancelRequestedAt != nil {
					cancelled.Store(true)
					cancel()
					return
				}
			}
		}
	}()
	return func() {
		stopWatch()
		<-done
	}, cancelled.Load
}

func (r *Runner) ack(ctx context.Context, messageID string) error {
	if err := r.store.RedisClient().XAck(ctx, r.cfg.RequestStream, r.cfg.Group, messageID).Err(); err != nil {
		return fmt.Errorf("ack sandbox execution message %s: %w", messageID, err)
	}
	return nil
}

// claimPending takes over at most n executions whose runner stopped
// heartbeating them.
func (r *Runner) claimPending(ctx context.Context, n int64) ([]redis.XMessage, error) {
	pending, err := r.store.RedisClient().XPendingExt(ctx, &redis.XPendingExtArgs{
		Stream: r.cfg.RequestStream,
		Group:  r.cfg.Group,
		Idle:   r.cfg.PendingIdle,
		Start:  "-",
		End:    "+",
		Count:  n,
	}).Result()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		if isNoGroupError(err) {
			return nil, r.ensureConsumerGroup(ctx)
		}
		return nil, fmt.Errorf("reclaim pending sandbox executions: %w", err)
	}
	if len(pending) == 0 {
		return nil, nil
	}
	messageIDs := make([]string, 0, len(pending))
	for _, entry := range pending {
		if _, mine := r.handling.Load(entry.ID); mine {
			continue
		}
		messageIDs = append(messageIDs, entry.ID)
	}
	if len(messageIDs) == 0 {
		return nil, nil
	}
	messages, err := r.store.RedisClient().XClaim(ctx, &redis.XClaimArgs{
		Stream:   r.cfg.RequestStream,
		Group:    r.cfg.Group,
		Consumer: r.cfg.Consumer,
		MinIdle:  r.cfg.PendingIdle,
		Messages: messageIDs,
	}).Result()
	if err != nil {
		return nil, fmt.Errorf("claim pending sandbox executions: %w", err)
	}
	return messages, nil
}

func (r *Runner) startPendingHeartbeat(parent context.Context, messageID string) func() {
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(r.cfg.HeartbeatEvery)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := r.store.RedisClient().XClaim(ctx, &redis.XClaimArgs{
					Stream:   r.cfg.RequestStream,
					Group:    r.cfg.Group,
					Consumer: r.cfg.Consumer,
					MinIdle:  0,
					Messages: []string{messageID},
				}).Err(); err != nil && ctx.Err() == nil {
					r.logger.Warn("sandbox execution pending heartbeat failed",
						slog.String("message_id", messageID),
						slog.String("error", err.Error()))
				}
			}
		}
	}()
	return func() {
		cancel()
		<-done
	}
}

// recoverRunningExecution handles a message redelivered for an execution that
// was already running. The previous runner died mid-execution with an unknown
// outcome, so rerunning it is unsafe; refuse rather than risk a double run.
func (r *Runner) recoverRunningExecution(ctx context.Context, messageID string, record *sandboxcontrol.ExecutionRecord) error {
	return r.failAndAck(ctx, messageID, record, "execution was interrupted before a durable result was recorded; refusing to rerun")
}

func (r *Runner) failAndAck(ctx context.Context, messageID string, record *sandboxcontrol.ExecutionRecord, reason string) error {
	if _, err := r.service.ApplyExecutionEvent(ctx, record.ID, sandboxcontrol.ExecutionEventRequest{
		EventType: sandboxcontrol.EventTypeExecutionFailed,
		Error:     reason,
		Metadata: map[string]string{
			"runner_consumer": r.cfg.Consumer,
			"runner_phase":    "recovery_failed",
		},
	}); err != nil {
		return err
	}
	return r.ack(ctx, messageID)
}

func isTerminalStatus(status string) bool {
	return status == sandboxcontrol.ExecutionStatusCompleted ||
		status == sandboxcontrol.ExecutionStatusFailed ||
		status == sandboxcontrol.ExecutionStatusCancelled
}

func eventPayload(message redis.XMessage) (string, error) {
	value, ok := message.Values["event"]
	if !ok {
		return "", fmt.Errorf("sandbox execution message %s has no event field", message.ID)
	}
	switch typed := value.(type) {
	case string:
		return typed, nil
	case []byte:
		return string(typed), nil
	default:
		return fmt.Sprint(typed), nil
	}
}

// LoadConfig reads the runner's stream consumer settings. A malformed
// duration or count keeps its default, as it always has.
func LoadConfig(l *config.Loader) Config {
	return Config{
		RequestStream:  l.StringEnv("AGENTAREA_SANDBOX_REQUEST_STREAM", sandboxcontrol.DefaultExecutionRequestStream),
		EventStream:    l.StringEnv("AGENTAREA_SANDBOX_EVENT_STREAM", sandboxcontrol.DefaultExecutionEventStream),
		Group:          l.StringEnv("AGENTAREA_SANDBOX_CONSUMER_GROUP", "agentarea-sandbox-runners"),
		Consumer:       l.StringEnv("AGENTAREA_SANDBOX_CONSUMER_NAME", defaultConsumerName()),
		Block:          lenientDuration(l, "AGENTAREA_SANDBOX_BLOCK_TIMEOUT", 5*time.Second),
		Concurrency:    concurrency(l),
		PendingIdle:    lenientDuration(l, "AGENTAREA_SANDBOX_PENDING_IDLE", 2*time.Minute),
		ReclaimEvery:   lenientDuration(l, "AGENTAREA_SANDBOX_RECLAIM_INTERVAL", 15*time.Second),
		HeartbeatEvery: lenientDuration(l, "AGENTAREA_SANDBOX_PENDING_HEARTBEAT", 30*time.Second),
	}
}

// concurrency is AGENTAREA_SANDBOX_RUNNER_CONCURRENCY: how many commands one
// runner runs at once.
func concurrency(l *config.Loader) int {
	n := l.IntEnv("AGENTAREA_SANDBOX_RUNNER_CONCURRENCY", 16)
	if n < 1 {
		l.Fail("AGENTAREA_SANDBOX_RUNNER_CONCURRENCY", errors.New("must be at least 1"))
	}
	return n
}

func defaultConsumerName() string {
	hostname, err := os.Hostname()
	if err != nil || hostname == "" {
		return "sandbox-runner"
	}
	return hostname
}

func lenientDuration(l *config.Loader, name string, fallback time.Duration) time.Duration {
	value, ok := l.OptionalEnv(name)
	if !ok {
		return fallback
	}
	duration, err := time.ParseDuration(value)
	if err != nil {
		return fallback
	}
	return duration
}
