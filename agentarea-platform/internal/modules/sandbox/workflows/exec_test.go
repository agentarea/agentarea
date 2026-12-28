package workflows

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/worker"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/durable"
	kobs "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/obs"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/sandboxcontract"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/warmpool"
)

type planeFunc func(ctx context.Context, req sandboxcontract.ExecutionRequest) (*warmpool.ExecuteResponse, error)

func (f planeFunc) Exec(ctx context.Context, req sandboxcontract.ExecutionRequest) (*warmpool.ExecuteResponse, error) {
	return f(ctx, req)
}

type rig struct {
	acts     *ExecActivities
	reader   *sdkmetric.ManualReader
	calls    atomic.Int32
	staged   []string
	metered  []string
	offloads []string
}

func newRig(t *testing.T, plane planeFunc) *rig {
	t.Helper()
	r := &rig{reader: sdkmetric.NewManualReader()}
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(r.reader))
	t.Cleanup(func() { _ = provider.Shutdown(context.Background()) })
	acts, err := NewExecActivities(ExecDeps{
		Plane: planeFunc(func(ctx context.Context, req sandboxcontract.ExecutionRequest) (*warmpool.ExecuteResponse, error) {
			r.calls.Add(1)
			return plane(ctx, req)
		}),
		Stage: func(_ context.Context, ws, task, project string) error {
			r.staged = append(r.staged, ws+"/"+task+"/"+project)
			return nil
		},
		Offload: func(_ context.Context, req api.ExecRequest, activityID, content string) string {
			r.offloads = append(r.offloads, req.TaskID)
			return content
		},
		ToolCall: func(context.Context) func(context.Context, bool, error) {
			return func(_ context.Context, success bool, err error) {
				r.metered = append(r.metered, fmt.Sprintf("%t %v", success, err))
			}
		},
		HeartbeatThrottle: 10 * time.Millisecond,
		Meter:             provider.Meter("test"),
		Log:               slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err != nil {
		t.Fatal(err)
	}
	r.acts = acts
	return r
}

func (r *rig) interruptions(t *testing.T) int64 {
	t.Helper()
	var data metricdata.ResourceMetrics
	if err := r.reader.Collect(context.Background(), &data); err != nil {
		t.Fatal(err)
	}
	for _, scope := range data.ScopeMetrics {
		for _, m := range scope.Metrics {
			if sum, ok := m.Data.(metricdata.Sum[int64]); ok && m.Name == kobs.SandboxExecInterrupted {
				var n int64
				for _, p := range sum.DataPoints {
					n += p.Value
				}
				return n
			}
		}
	}
	return 0
}

// runs is a sandbox runtime that starts the command and answers res.
func runs(res *warmpool.ExecuteResponse) planeFunc {
	return func(ctx context.Context, _ sandboxcontract.ExecutionRequest) (*warmpool.ExecuteResponse, error) {
		if err := sandboxcontract.Start(ctx); err != nil {
			return nil, err
		}
		return res, nil
	}
}

// marks records the heartbeat marks an attempt sends.
func marks(env *testsuite.TestActivityEnvironment) func() []execMark {
	var mu sync.Mutex
	var got []execMark
	env.SetOnActivityHeartbeatListener(func(_ *activity.Info, details converter.EncodedValues) {
		var mark execMark
		if details.HasValues() && details.Get(&mark) == nil {
			mu.Lock()
			got = append(got, mark)
			mu.Unlock()
		}
	})
	return func() []execMark {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(got)
	}
}

func request() api.ExecRequest {
	return api.ExecRequest{
		WorkspaceID: "ws1", UserID: "u1", AgentID: "a1", TaskID: "t1", FilesTaskID: "parent1",
		Command: "make build", ProjectID: "p1",
	}
}

func newEnv() *testsuite.TestActivityEnvironment {
	env := (&testsuite.WorkflowTestSuite{}).NewTestActivityEnvironment()
	env.SetTestTimeout(10 * time.Second)
	return env
}

// run executes SandboxExec and returns the error it raised, as the worker gets it before
// mapping it to a Temporal failure.
func run(t *testing.T, r *rig, env *testsuite.TestActivityEnvironment, req api.ExecRequest) (api.ExecResult, error) {
	t.Helper()
	var raised error
	env.RegisterActivityWithOptions(func(ctx context.Context, req api.ExecRequest) (api.ExecResult, error) {
		res, err := r.acts.SandboxExec(ctx, req)
		raised = err
		return res, err
	}, activity.RegisterOptions{Name: api.ActivitySandboxExec})
	val, err := env.ExecuteActivity(api.ActivitySandboxExec, req)
	if err != nil {
		if raised == nil {
			t.Fatalf("the activity failed with %v but raised nothing", err)
		}
		return api.ExecResult{}, raised
	}
	var res api.ExecResult
	if err := val.Get(&res); err != nil {
		t.Fatal(err)
	}
	return res, nil
}

func sandboxUnavailable(t *testing.T, err error) {
	t.Helper()
	var app *durable.ApplicationError
	if !errors.As(err, &app) || app.Type != api.ErrTypeSandboxUnavailable || app.NonRetryable {
		t.Fatalf("error %v", err)
	}
	if len(app.Details) != 1 || app.Details[0].(map[string]any)["service"] != "Sandbox" {
		t.Fatalf("details %v", app.Details)
	}
}

func TestACommandThatExitsNonZeroIsAnAnswer(t *testing.T) {
	var got sandboxcontract.ExecutionRequest
	r := newRig(t, func(ctx context.Context, req sandboxcontract.ExecutionRequest) (*warmpool.ExecuteResponse, error) {
		got = req
		return runs(&warmpool.ExecuteResponse{ExitCode: 2, Stdout: "built\n", Stderr: "warning\n"})(ctx, req)
	})
	env := newEnv()
	sent := marks(env)
	res, err := run(t, r, env, request())
	if err != nil {
		t.Fatal(err)
	}
	if res.Success || res.ExitCode == nil || *res.ExitCode != 2 || res.Outcome != "exit" ||
		res.Result != "exit_code: 2\nstdout:\nbuilt\nstderr:\nwarning" || res.Attempt != 1 {
		t.Fatalf("result %+v", res)
	}
	if got.TaskID != "parent1" || got.WorkspaceID != "ws1" || got.Command.CommandBody != "make build" || got.Command.TimeoutSeconds != 0 {
		t.Fatalf("ran %+v", got)
	}
	if len(r.staged) != 1 || r.staged[0] != "ws1/parent1/p1" || len(r.offloads) != 1 {
		t.Fatalf("staged %v, offloaded %v", r.staged, r.offloads)
	}
	if len(r.metered) != 1 || r.metered[0] != "false <nil>" {
		t.Fatalf("metered %v", r.metered)
	}
	if got := sent(); !slices.Equal(got, []execMark{{Started: true}}) {
		t.Fatalf("marks %v", got)
	}
}

func TestACommandThatNeverStartedFailsRetryablyAsSandboxUnavailable(t *testing.T) {
	r := newRig(t, func(context.Context, sandboxcontract.ExecutionRequest) (*warmpool.ExecuteResponse, error) {
		return nil, fmt.Errorf("%w: no capacity", sandboxcontract.ErrNotStarted)
	})
	env := newEnv()
	sent := marks(env)
	_, err := run(t, r, env, request())
	sandboxUnavailable(t, err)
	if got := sent(); len(got) != 0 {
		t.Fatalf("a command that never started sent marks %v", got)
	}
}

type refusedStart struct{}

func (refusedStart) Error() string         { return "refused" }
func (refusedStart) FailureReason() string { return "the free compute of this month is used up" }

func TestARefusedSandboxIsAnAnswerWithItsReasonNotARetry(t *testing.T) {
	r := newRig(t, func(context.Context, sandboxcontract.ExecutionRequest) (*warmpool.ExecuteResponse, error) {
		return nil, fmt.Errorf("%w: %w", sandboxcontract.ErrNotStarted, refusedStart{})
	})
	res, err := run(t, r, newEnv(), request())
	if err != nil || res.Success || !strings.Contains(res.Error, "the free compute of this month is used up") {
		t.Fatalf("answered %+v, %v", res, err)
	}
}

func TestAnyFailureBeforeTheSandboxStartsTheCommandIsRetryable(t *testing.T) {
	r := newRig(t, func(context.Context, sandboxcontract.ExecutionRequest) (*warmpool.ExecuteResponse, error) {
		return nil, errors.New("resume sandbox: provider answered 503")
	})
	_, err := run(t, r, newEnv(), request())
	sandboxUnavailable(t, err)
}

func TestACommandTheSandboxRefusedAfterItsStartIsUnmarkedAndRetryable(t *testing.T) {
	r := newRig(t, func(ctx context.Context, _ sandboxcontract.ExecutionRequest) (*warmpool.ExecuteResponse, error) {
		if err := sandboxcontract.Start(ctx); err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("%w: executor connection refused", sandboxcontract.ErrNotStarted)
	})
	env := newEnv()
	sent := marks(env)
	_, err := run(t, r, env, request())
	sandboxUnavailable(t, err)
	if got := sent(); !slices.Equal(got, []execMark{{Started: true}, {Started: false}}) {
		t.Fatalf("marks %v", got)
	}
}

func TestACommandThatFailedAfterItStartedIsAnAnswer(t *testing.T) {
	r := newRig(t, func(ctx context.Context, _ sandboxcontract.ExecutionRequest) (*warmpool.ExecuteResponse, error) {
		if err := sandboxcontract.Start(ctx); err != nil {
			return nil, err
		}
		return nil, errors.New("sandbox execution did not prove quiescence")
	})
	res, err := run(t, r, newEnv(), request())
	if err != nil || res.Success || !strings.Contains(res.Result, "sandbox execution failed") {
		t.Fatalf("result %+v, error %v", res, err)
	}
}

// interruptedAttempt runs an attempt the worker loses (its context ends) inside the sandbox
// runtime, after start when started, and returns the last mark the attempt sent.
func interruptedAttempt(t *testing.T, started bool) (execMark, bool) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	r := newRig(t, func(ctx context.Context, _ sandboxcontract.ExecutionRequest) (*warmpool.ExecuteResponse, error) {
		if started {
			if err := sandboxcontract.Start(ctx); err != nil {
				return nil, err
			}
		}
		cancel()
		<-ctx.Done()
		return nil, ctx.Err()
	})
	env := newEnv()
	env.SetWorkerOptions(worker.Options{BackgroundActivityContext: ctx})
	sent := marks(env)
	if _, err := run(t, r, env, request()); !errors.Is(err, context.Canceled) {
		t.Fatalf("error %v", err)
	}
	got := sent()
	if len(got) == 0 {
		return execMark{}, false
	}
	return got[len(got)-1], true
}

func TestARetryOfACommandInterruptedBeforeTheSandboxStartedItRunsIt(t *testing.T) {
	mark, sent := interruptedAttempt(t, false)
	r := newRig(t, runs(&warmpool.ExecuteResponse{Stdout: "ok"}))
	env := newEnv()
	if sent {
		env.SetHeartbeatDetails(mark)
	}
	res, err := run(t, r, env, request())
	if err != nil || !res.Success || res.Result != "ok" || r.calls.Load() != 1 {
		t.Fatalf("result %+v, error %v, %d calls", res, err, r.calls.Load())
	}
}

func TestARetryOfACommandInterruptedAfterTheSandboxStartedItAnswersInterrupted(t *testing.T) {
	mark, sent := interruptedAttempt(t, true)
	if !sent || !mark.Started {
		t.Fatalf("the attempt left mark %+v (sent %t)", mark, sent)
	}
	r := newRig(t, runs(&warmpool.ExecuteResponse{}))
	env := newEnv()
	env.SetHeartbeatDetails(mark)
	res, err := run(t, r, env, request())
	if err != nil {
		t.Fatal(err)
	}
	if r.calls.Load() != 0 || len(r.staged) != 0 {
		t.Fatalf("the interrupted command ran again: %d calls, staged %v", r.calls.Load(), r.staged)
	}
	if res.Success || res.Outcome != "interrupted" || res.ExitCode != nil ||
		!strings.Contains(res.Result, "may have partly run") || !strings.Contains(res.Result, "exit code is unknown") ||
		!strings.Contains(res.Result, "output was not captured") {
		t.Fatalf("result %+v", res)
	}
	if n := r.interruptions(t); n != 1 {
		t.Fatalf("%d interruptions counted", n)
	}
	if len(r.metered) != 1 || r.metered[0] != "false <nil>" {
		t.Fatalf("metered %v", r.metered)
	}
}

func TestACancelledCommandEndsWithItsContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	running := make(chan struct{})
	r := newRig(t, func(ctx context.Context, _ sandboxcontract.ExecutionRequest) (*warmpool.ExecuteResponse, error) {
		if err := sandboxcontract.Start(ctx); err != nil {
			return nil, err
		}
		close(running)
		<-ctx.Done()
		return nil, ctx.Err()
	})
	env := newEnv()
	env.SetWorkerOptions(worker.Options{BackgroundActivityContext: ctx})
	go func() {
		<-running
		cancel()
	}()
	_, err := run(t, r, env, request())
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error %v", err)
	}
	if len(r.metered) != 1 || r.metered[0] != "false context canceled" {
		t.Fatalf("metered %v", r.metered)
	}
}

// The SDK holds a heartbeat recorded within its throttle interval of the last one it sent;
// each mark is recorded past that interval, so it is sent, not held.
func TestEachMarkIsRecordedPastTheThrottleAfterTheLast(t *testing.T) {
	var mu sync.Mutex
	var at []time.Time
	h := &heartbeats{ctx: context.Background(), gap: 40 * time.Millisecond, record: func(context.Context, ...any) {
		mu.Lock()
		at = append(at, time.Now())
		mu.Unlock()
	}}
	if err := h.send(nil); err != nil {
		t.Fatal(err)
	}
	if err := h.start(context.Background()); err != nil {
		t.Fatal(err)
	}
	h.unmark()
	if len(at) != 3 {
		t.Fatalf("%d marks recorded", len(at))
	}
	for i := 1; i < len(at); i++ {
		if d := at[i].Sub(at[i-1]); d < h.gap {
			t.Fatalf("mark %d recorded %s after the one before, within the %s gap", i, d, h.gap)
		}
	}
}

func TestAStartThatCannotBeMarkedLeavesTheCommandUnrun(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	recorded := 0
	h := &heartbeats{ctx: ctx, gap: time.Hour, record: func(context.Context, ...any) { recorded++ }}
	if err := h.send(nil); err != nil {
		t.Fatal(err)
	}
	cancel()
	err := sandboxcontract.Start(sandboxcontract.WithStart(ctx, h.start))
	if !errors.Is(err, sandboxcontract.ErrNotStarted) || recorded != 1 || h.marked() {
		t.Fatalf("error %v, %d recorded, marked %t", err, recorded, h.marked())
	}
}
