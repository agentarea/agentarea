package app

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"go.opentelemetry.io/otel"

	kblob "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/blob"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	kdurable "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/durable"
	knetguard "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/netguard"
	kobs "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/obs"
	runsservice "github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/service"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox"
	sandboxapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/workflows"
	"github.com/agentarea/agentarea/agentarea-platform/internal/profiles/cluster/blob"
)

// sandboxExecDeps are what the mcp role's sandbox queue worker is built over.
type sandboxExecDeps struct {
	Plane workflows.Plane
	DB    db.Database
	Blob  kblob.Config
	Out   knetguard.Clients
	// Slots is how many commands the worker runs at once (AGENTAREA_SANDBOX_RUNNER_CONCURRENCY).
	Slots   int
	Pollers int
	// HeartbeatThrottle is the worker's (durable.Config.HeartbeatThrottle).
	HeartbeatThrottle time.Duration
	Log               *slog.Logger
}

// sandboxExecWorker registers SandboxExec on a worker of the sandbox queue (ADR-0067):
// the agent's shell commands run on this process's plane, project files are staged and
// long output kept in the artifacts bucket, as ExecuteTool does.
func sandboxExecWorker(newWorker func(queue string, limits kdurable.Limits) kdurable.Worker, d sandboxExecDeps) (kdurable.Worker, error) {
	files := sandbox.New(sandbox.Deps{
		DB: d.DB, Blob: blob.New(d.Blob).Artifacts(), Config: sandbox.Config{Bucket: d.Blob.ArtifactsBucket}, Out: d.Out, Log: d.Log,
	})
	tools, err := runsservice.NewToolTelemetry(otel.Meter(kobs.MeterScope))
	if err != nil {
		return nil, err
	}
	ws := files.TaskWorkspace()
	acts, err := files.ExecActivities(workflows.ExecDeps{
		Plane: d.Plane,
		Offload: func(ctx context.Context, req sandboxapi.ExecRequest, activityID, content string) string {
			p := runsservice.Principal{WorkspaceID: req.WorkspaceID, UserID: req.UserID, AgentID: req.AgentID}
			return runsservice.OffloadOutput(ctx, ws, d.Log, p, req.TaskID, req.FilesTaskID, runsservice.ToolOutputID(activityID), content)
		},
		ToolCall:          tools.SandboxCall,
		HeartbeatThrottle: d.HeartbeatThrottle,
		Meter:             otel.Meter(kobs.MeterScope),
		Log:               d.Log,
	})
	if err != nil {
		return nil, err
	}
	w := newWorker(sandboxapi.QueueSandbox, kdurable.Limits{
		MaxActivities: d.Slots, ActivityPollers: min(d.Pollers, d.Slots), MaxWorkflows: 2, WorkflowPollers: 2,
	})
	workflows.RegisterExec(w, acts)
	if err := registered(w, []string{sandboxapi.ActivitySandboxExec}); err != nil {
		return nil, fmt.Errorf("sandbox worker: %w", err)
	}
	return w, nil
}
