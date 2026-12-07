package app

import (
	"context"
	"log/slog"
	"testing"
	"time"

	kblob "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/blob"
	kdurable "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/durable"
	sandboxapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/sandboxcontrol"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/warmpool"
)

type kindsWorker struct {
	kdurable.Worker
	queue  string
	limits kdurable.Limits
	kinds  map[string]kdurable.ActivityKind
}

func (w *kindsWorker) RegisterActivity(a kdurable.Activity) { w.kinds[a.Name] = a.Kind }

func (w *kindsWorker) Kinds() map[string]kdurable.ActivityKind { return w.kinds }

type noPlane struct{}

func (noPlane) Exec(context.Context, sandboxcontrol.ExecutionCreateRequest) (*warmpool.ExecuteResponse, error) {
	return &warmpool.ExecuteResponse{}, nil
}

func TestTheMCPRoleServesSandboxExecOnTheSandboxQueue(t *testing.T) {
	w := &kindsWorker{kinds: map[string]kdurable.ActivityKind{}}
	_, err := sandboxExecWorker(func(queue string, limits kdurable.Limits) kdurable.Worker {
		w.queue, w.limits = queue, limits
		return w
	}, sandboxExecDeps{
		Plane: noPlane{}, Blob: kblob.Config{Region: "ru-1", ArtifactsBucket: "artifacts"}, Out: testOutbound(t),
		Slots: 16, Pollers: 5, HeartbeatThrottle: 2 * time.Second, Log: slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatal(err)
	}
	if w.queue != sandboxapi.QueueSandbox || w.kinds[sandboxapi.ActivitySandboxExec] != kdurable.KindData || len(w.kinds) != 1 {
		t.Fatalf("queue %q, activities %v", w.queue, w.kinds)
	}
	if w.limits.MaxActivities != 16 || w.limits.ActivityPollers != 5 || w.limits.Validate() != nil {
		t.Fatalf("limits %+v", w.limits)
	}
}
