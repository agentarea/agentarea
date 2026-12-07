package sandboxrunner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	redis "github.com/redis/go-redis/v9"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/sandboxcontrol"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/warmpool"
)

// gateExecutor holds every command until release closes (or its context ends)
// and reports how many it holds at once.
type gateExecutor struct {
	release chan struct{}
	mu      sync.Mutex
	running int
	peak    int
	entered chan int
}

func newGateExecutor() *gateExecutor {
	return &gateExecutor{release: make(chan struct{}), entered: make(chan int, 100)}
}

func (e *gateExecutor) ExecuteSandbox(ctx context.Context, _ warmpool.ExecuteRequest) (*warmpool.ExecuteResponse, error) {
	e.mu.Lock()
	e.running++
	e.peak = max(e.peak, e.running)
	e.entered <- e.running
	e.mu.Unlock()
	defer func() { e.mu.Lock(); e.running--; e.mu.Unlock() }()
	select {
	case <-e.release:
		return &warmpool.ExecuteResponse{ExitCode: 0}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// waitHeld waits until n commands are held at once.
func (e *gateExecutor) waitHeld(t *testing.T, n int) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case running := <-e.entered:
			if running >= n {
				return
			}
		case <-deadline:
			t.Fatalf("never held %d commands at once (peak %d)", n, e.peak)
		}
	}
}

type concurrentFixture struct {
	runner *Runner
	store  *sandboxcontrol.RedisStore
	ids    []string
}

func newConcurrentFixture(t *testing.T, cfg Config, executor SandboxExecutor, tasks int) concurrentFixture {
	t.Helper()
	server := miniredis.RunT(t)
	store, err := sandboxcontrol.NewRedisStore(redis.NewClient(&redis.Options{Addr: server.Addr()}), "runner-concurrent", time.Hour, testRunnerExecutionPolicy(), sandboxcontrol.WithEventStreams("concurrent.requests", "concurrent.events", "test"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.RedisClient().Close() })
	cfg.RequestStream, cfg.EventStream, cfg.Block = "concurrent.requests", "concurrent.events", 20*time.Millisecond
	runner := New(cfg, store, executor, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := runner.ensureConsumerGroup(context.Background()); err != nil {
		t.Fatal(err)
	}
	ids := make([]string, tasks)
	for i := range ids {
		record, err := runner.service.CreateExecution(context.Background(), sandboxcontrol.ExecutionCreateRequest{
			WorkspaceID: "workspace-1",
			TaskID:      fmt.Sprintf("task-%d", i),
			Command:     warmpool.ExecuteRequest{CommandBody: "make estimate"},
		})
		if err != nil {
			t.Fatal(err)
		}
		ids[i] = record.ID
	}
	return concurrentFixture{runner: runner, store: store, ids: ids}
}

func (f concurrentFixture) run(t *testing.T) (stop func() error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- f.runner.Run(ctx) }()
	t.Cleanup(cancel)
	return func() error { cancel(); return <-done }
}

func (f concurrentFixture) waitAll(t *testing.T, status string) []*sandboxcontrol.ExecutionRecord {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	records := make([]*sandboxcontrol.ExecutionRecord, len(f.ids))
	for i, id := range f.ids {
		for {
			record, err := f.runner.service.GetExecution(context.Background(), id)
			if err != nil {
				t.Fatal(err)
			}
			if record.Status == status {
				records[i] = record
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("execution %s is %q, want %q", id, record.Status, status)
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	return records
}

func TestRunnerRunsCommandsOfDifferentTasksAtOnce(t *testing.T) {
	executor := newGateExecutor()
	f := newConcurrentFixture(t, Config{Concurrency: 16}, executor, 13)
	stop := f.run(t)

	executor.waitHeld(t, 13)
	close(executor.release)
	f.waitAll(t, sandboxcontrol.ExecutionStatusCompleted)
	if err := stop(); !errors.Is(err, context.Canceled) {
		t.Fatalf("Run() = %v", err)
	}
}

func TestRunnerHoldsNoMoreCommandsThanItsConcurrency(t *testing.T) {
	executor := newGateExecutor()
	f := newConcurrentFixture(t, Config{Concurrency: 3}, executor, 7)
	stop := f.run(t)

	executor.waitHeld(t, 3)
	time.Sleep(100 * time.Millisecond)
	if executor.peak != 3 {
		t.Fatalf("held %d commands at once, want 3", executor.peak)
	}
	// A runner reads no more than it can start, so the rest stay unclaimed
	// for other runners.
	pending, err := f.store.RedisClient().XPending(context.Background(), "concurrent.requests", f.runner.cfg.Group).Result()
	if err != nil {
		t.Fatal(err)
	}
	if pending.Count != 3 {
		t.Fatalf("runner claimed %d messages, want 3", pending.Count)
	}
	close(executor.release)
	f.waitAll(t, sandboxcontrol.ExecutionStatusCompleted)
	_ = stop()
}

func TestStoppingRunnerLetsCommandsFinishWithinTheDrain(t *testing.T) {
	executor := newGateExecutor()
	f := newConcurrentFixture(t, Config{Concurrency: 4, Drain: 5 * time.Second}, executor, 4)
	stop := f.run(t)
	executor.waitHeld(t, 4)

	stopped := make(chan error, 1)
	go func() { stopped <- stop() }()
	time.Sleep(50 * time.Millisecond)
	close(executor.release)
	if err := <-stopped; !errors.Is(err, context.Canceled) {
		t.Fatalf("Run() = %v", err)
	}
	f.waitAll(t, sandboxcontrol.ExecutionStatusCompleted)
}

func TestStoppingRunnerRecordsCommandsPastTheDrainAsFailed(t *testing.T) {
	executor := newGateExecutor()
	f := newConcurrentFixture(t, Config{Concurrency: 4, Drain: 50 * time.Millisecond}, executor, 4)
	stop := f.run(t)
	executor.waitHeld(t, 4)

	if err := stop(); !errors.Is(err, context.Canceled) {
		t.Fatalf("Run() = %v", err)
	}
	for _, record := range f.waitAll(t, sandboxcontrol.ExecutionStatusFailed) {
		if !strings.Contains(record.Error, errRunnerStopped.Error()) {
			t.Fatalf("error = %q, want it to say the runner stopped", record.Error)
		}
	}
	pending, err := f.store.RedisClient().XPending(context.Background(), "concurrent.requests", f.runner.cfg.Group).Result()
	if err != nil {
		t.Fatal(err)
	}
	if pending.Count != 0 {
		t.Fatalf("%d messages left unacked", pending.Count)
	}
}

func TestReclaimSkipsTheRunnersOwnLiveMessages(t *testing.T) {
	f := newConcurrentFixture(t, Config{Consumer: "live-runner", PendingIdle: time.Millisecond}, &recordingSandboxExecutor{}, 1)
	ctx := context.Background()
	streams, err := f.store.RedisClient().XReadGroup(ctx, &redis.XReadGroupArgs{
		Group: f.runner.cfg.Group, Consumer: "live-runner", Streams: []string{"concurrent.requests", ">"}, Count: 1,
	}).Result()
	if err != nil {
		t.Fatal(err)
	}
	f.runner.handling.Store(streams[0].Messages[0].ID, struct{}{})
	time.Sleep(5 * time.Millisecond)

	messages, err := f.runner.claimPending(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 0 {
		t.Fatalf("reclaimed %d of its own live messages", len(messages))
	}
}
