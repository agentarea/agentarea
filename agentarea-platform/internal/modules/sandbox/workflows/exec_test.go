package workflows

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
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
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/sandboxcontrol"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/warmpool"
)

type planeFunc func(ctx context.Context, req sandboxcontrol.ExecutionCreateRequest) (*warmpool.ExecuteResponse, error)

func (f planeFunc) Exec(ctx context.Context, req sandboxcontrol.ExecutionCreateRequest) (*warmpool.ExecuteResponse, error) {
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
		Plane: planeFunc(func(ctx context.Context, req sandboxcontrol.ExecutionCreateRequest) (*warmpool.ExecuteResponse, error) {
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
		Meter: provider.Meter("test"),
		Log:   slog.New(slog.NewTextHandler(io.Discard, nil)),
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

func request() api.ExecRequest {
	return api.ExecRequest{
		WorkspaceID: "ws1", UserID: "u1", AgentID: "a1", TaskID: "t1", FilesTaskID: "parent1",
		Command: "make build", ProjectID: "p1",
	}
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

func TestACommandThatExitsNonZeroIsAnAnswer(t *testing.T) {
	var got sandboxcontrol.ExecutionCreateRequest
	r := newRig(t, func(_ context.Context, req sandboxcontrol.ExecutionCreateRequest) (*warmpool.ExecuteResponse, error) {
		got = req
		return &warmpool.ExecuteResponse{ExitCode: 2, Stdout: "built\n", Stderr: "warning\n"}, nil
	})
	res, err := run(t, r, (&testsuite.WorkflowTestSuite{}).NewTestActivityEnvironment(), request())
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
}

func TestACommandThatNeverStartedFailsRetryablyAsSandboxUnavailable(t *testing.T) {
	r := newRig(t, func(context.Context, sandboxcontrol.ExecutionCreateRequest) (*warmpool.ExecuteResponse, error) {
		return nil, fmt.Errorf("%w: no capacity", sandboxcontract.ErrNotStarted)
	})
	env := (&testsuite.WorkflowTestSuite{}).NewTestActivityEnvironment()
	var last atomic.Value
	env.SetOnActivityHeartbeatListener(func(_ *activity.Info, details converter.EncodedValues) {
		var mark execMark
		if details.HasValues() && details.Get(&mark) == nil {
			last.Store(mark)
		}
	})
	_, err := run(t, r, env, request())
	var app *durable.ApplicationError
	if !errors.As(err, &app) || app.Type != api.ErrTypeSandboxUnavailable || app.NonRetryable {
		t.Fatalf("error %v", err)
	}
	if len(app.Details) != 1 || app.Details[0].(map[string]any)["service"] != "Sandbox" {
		t.Fatalf("details %v", app.Details)
	}
	if mark, _ := last.Load().(execMark); mark.Started {
		t.Fatal("a command that never started is left marked as started, so its retry would not run it")
	}
}

func TestARetryOfAStartedCommandAnswersInterruptedWithoutRunningIt(t *testing.T) {
	r := newRig(t, func(context.Context, sandboxcontrol.ExecutionCreateRequest) (*warmpool.ExecuteResponse, error) {
		return &warmpool.ExecuteResponse{}, nil
	})
	env := (&testsuite.WorkflowTestSuite{}).NewTestActivityEnvironment()
	env.SetHeartbeatDetails(execMark{Started: true})
	res, err := run(t, r, env, request())
	if err != nil {
		t.Fatal(err)
	}
	if r.calls.Load() != 0 || len(r.staged) != 0 {
		t.Fatalf("the interrupted command ran again: %d calls, staged %v", r.calls.Load(), r.staged)
	}
	if res.Success || res.Outcome != "interrupted" || res.ExitCode != nil ||
		!strings.Contains(res.Result, "may have partly run") || !strings.Contains(res.Result, "exit code is unknown") {
		t.Fatalf("result %+v", res)
	}
	if n := r.interruptions(t); n != 1 {
		t.Fatalf("%d interruptions counted", n)
	}
	if len(r.metered) != 1 || r.metered[0] != "false <nil>" {
		t.Fatalf("metered %v", r.metered)
	}
}

func TestARetryOfACommandThatNeverStartedRunsIt(t *testing.T) {
	r := newRig(t, func(context.Context, sandboxcontrol.ExecutionCreateRequest) (*warmpool.ExecuteResponse, error) {
		return &warmpool.ExecuteResponse{Stdout: "ok"}, nil
	})
	env := (&testsuite.WorkflowTestSuite{}).NewTestActivityEnvironment()
	env.SetHeartbeatDetails(execMark{})
	res, err := run(t, r, env, request())
	if err != nil || !res.Success || res.Result != "ok" || r.calls.Load() != 1 {
		t.Fatalf("result %+v, error %v, %d calls", res, err, r.calls.Load())
	}
}

func TestACancelledCommandEndsWithItsContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	running := make(chan struct{})
	r := newRig(t, func(ctx context.Context, _ sandboxcontrol.ExecutionCreateRequest) (*warmpool.ExecuteResponse, error) {
		close(running)
		<-ctx.Done()
		return nil, ctx.Err()
	})
	env := (&testsuite.WorkflowTestSuite{}).NewTestActivityEnvironment()
	env.SetWorkerOptions(worker.Options{BackgroundActivityContext: ctx})
	env.SetTestTimeout(10 * time.Second)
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
