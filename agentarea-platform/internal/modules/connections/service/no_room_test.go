package service

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"go.opentelemetry.io/otel/metric/noop"

	catalogapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/catalog/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/gateway"
)

type startRefusal struct{ full bool }

func (startRefusal) Error() string             { return "refused" }
func (startRefusal) FailureReason() string     { return "no connected machine has 2.0 GiB free" }
func (startRefusal) RetryDelay() time.Duration { return time.Second }
func (r startRefusal) NoCapacity() bool        { return r.full }

// refusing is a runtime that starts nothing, and keeps the task it was asked for.
type refusing struct {
	gateway.Runtime
	err  error
	task string
}

func (r *refusing) Load(_ context.Context, id, task string) (gateway.Target, error) {
	r.task = task
	return gateway.Target{InstanceID: id, WorkspaceID: "ws"}, nil
}

func (r *refusing) Admit(context.Context, gateway.Target, string, *gateway.ColdStart) (gateway.Admission, error) {
	return gateway.Admission{}, r.err
}

// A start refused for want of room is waited out by the run; one that cannot
// succeed is the tool's result. Through the real gateway and its client.
func TestACallWithNoRoomWaitsAndAFailedStartDoesNot(t *testing.T) {
	telemetry, err := gateway.NewTelemetry(noop.Meter{}, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, full := range []bool{true, false} {
		f, _ := newVerifyFixture(t, http.DefaultTransport)
		ctx := context.Background()
		image := "ghcr.io/acme/browser:1"
		specID := f.spec(t, catalogapi.MCPSpec{Name: "browser", DockerImageURL: &image})
		v, err := f.svc.CreateInstance(ctx, f.c, InstanceCreate{Name: "browser", ServerSpecID: specID, JSONSpec: map[string]any{}})
		if err != nil {
			t.Fatal(err)
		}
		f.waitTerminal(t, v.Instance.ID)
		rt := &refusing{err: startRefusal{full: full}}
		g, err := gateway.New(gateway.Options{Runtime: rt, LeaseTTL: time.Minute, Telemetry: telemetry, Log: slog.New(slog.DiscardHandler),
			Workloads: http.DefaultTransport, URLs: http.DefaultTransport})
		if err != nil {
			t.Fatal(err)
		}
		f.svc.d.Runtime = gwRuntime{h: g}
		res, err := f.svc.ExecuteTool(ctx, f.c.Workspace, api.MCPCall{InstanceID: v.Instance.ID, TaskID: "task-1", Tool: "open"})
		waits, ok := errors.AsType[*api.ServerUnreachableError](err)
		if ok != full || ok && !waits.NoCapacity || !full && (err != nil || res.Success) {
			t.Errorf("full=%t: %+v, err %v", full, res, err)
		}
		if rt.task != "task-1" {
			t.Errorf("the gateway was asked for task %q", rt.task)
		}
	}
}
