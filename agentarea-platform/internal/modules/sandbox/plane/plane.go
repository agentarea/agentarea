// Package plane assembles the sandbox: the provider runtime under the task
// workspace, the control API the platform calls, the command path (Exec) and
// the warm-pool task GC. The mcp role runs all of it.
package plane

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/redis/go-redis/v9"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/config"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/events"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/netguard"
	usage "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/resourceusage"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/artifactstore"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/builtin"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/httpapi"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/sandboxcontract"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/sandboxplacement"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/sandboxruntime"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/warmpool"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/workspace"
)

// Built-in sandbox kinds: the shared executor container or the warm pool.
const (
	BuiltinDocker     = "docker"
	BuiltinKubernetes = "kubernetes"
)

// Config is the sandbox's environment: the plane's own variables and those of
// the command policy, the runtime, the workspace store and the control API.
type Config struct {
	RedisURL           string
	Provider           string
	ExecutorURL        string
	AllowWeakIsolation bool
	ActivationSecret   string
	Kubeconfig         string
	Namespace          string
	Region             string
	TaskGCInterval     time.Duration
	// Exec admits a command and bounds how long it runs.
	Exec sandboxcontract.ExecutionPolicy
	// ExecConcurrency is how many commands the process runs at once
	// (AGENTAREA_SANDBOX_EXEC_CONCURRENCY): the sandbox queue worker's slots.
	ExecConcurrency int
	Runtime         sandboxruntime.Config
	Workspace       workspace.RepositoryConfig
	Secrets         httpapi.Secrets
}

// LoadConfig reads every sandbox variable; l reports what is missing or malformed.
func LoadConfig(l *config.Loader) Config {
	provider := strings.ToLower(strings.TrimSpace(l.StringEnv("AGENTAREA_SANDBOX_PROVIDER", "")))
	c := Config{
		RedisURL:           l.RequiredEnv("AGENTAREA_REDIS_URL"),
		Provider:           provider,
		ExecutorURL:        l.StringEnv("AGENTAREA_SANDBOX_EXECUTOR_URL", ""),
		AllowWeakIsolation: l.StringEnv("AGENTAREA_SANDBOX_ALLOW_WEAK_ISOLATION", "") == "true",
		ActivationSecret:   l.StringEnv("AGENTAREA_SANDBOX_ACTIVATION_SECRET", ""),
		Kubeconfig:         l.StringEnv("KUBECONFIG", ""),
		Namespace:          l.StringEnv("AGENTAREA_K8S_NAMESPACE", "agentarea"),
		Region:             l.StringEnv("AGENTAREA_SANDBOX_REGION", ""),
		TaskGCInterval:     l.DurationEnv("AGENTAREA_SANDBOX_TASK_GC_INTERVAL", 30*time.Second),
		Exec:               loadExecutionPolicy(l),
		ExecConcurrency:    l.IntEnv("AGENTAREA_SANDBOX_EXEC_CONCURRENCY", 16),
		Runtime:            sandboxruntime.LoadConfig(l, provider),
		Workspace:          workspace.LoadConfig(l),
		Secrets:            httpapi.LoadSecrets(l),
	}
	if c.ExecConcurrency < 1 {
		l.Fail("AGENTAREA_SANDBOX_EXEC_CONCURRENCY", errors.New("must be at least 1"))
	}
	c.Runtime.CapacityWait = positiveDuration(l, "AGENTAREA_SANDBOX_QUEUE_TIMEOUT")
	if sandboxruntime.External(provider) && c.Runtime.SaveGrace > 0 && (c.TaskGCInterval <= 0 || c.TaskGCInterval >= c.Runtime.SaveGrace) {
		l.Fail("AGENTAREA_SANDBOX_TASK_GC_INTERVAL", errors.New("must be positive and shorter than AGENTAREA_SANDBOX_SAVE_GRACE, or the provider deletes a sandbox before the reaper saves its files"))
	}
	return c
}

// loadExecutionPolicy reads the command admission policy, which has no defaults.
func loadExecutionPolicy(l *config.Loader) sandboxcontract.ExecutionPolicy {
	maxTimeout, err := strconv.Atoi(l.StringEnv("AGENTAREA_SANDBOX_MAX_EXEC_SECONDS", ""))
	if err != nil || maxTimeout <= 0 {
		l.Fail("AGENTAREA_SANDBOX_MAX_EXEC_SECONDS", errors.New("must be a positive integer"))
	}
	defaultTimeout, err := strconv.Atoi(l.StringEnv("AGENTAREA_SANDBOX_EXEC_SECONDS", ""))
	if err != nil || defaultTimeout <= 0 || defaultTimeout > maxTimeout {
		l.Fail("AGENTAREA_SANDBOX_EXEC_SECONDS", errors.New("must be a positive integer no greater than AGENTAREA_SANDBOX_MAX_EXEC_SECONDS"))
	}
	return sandboxcontract.ExecutionPolicy{
		DefaultTimeoutSeconds: defaultTimeout,
		MaxTimeoutSeconds:     maxTimeout,
		CompletionGrace:       positiveDuration(l, "AGENTAREA_SANDBOX_COMPLETION_GRACE"),
	}
}

func positiveDuration(l *config.Loader, name string) time.Duration {
	d, err := time.ParseDuration(l.StringEnv(name, ""))
	if err != nil || d <= 0 {
		l.Fail(name, errors.New("must be a positive duration"))
	}
	return d
}

// Builtin is the built-in sandbox the plane runs for builtinKind: builtinKind
// itself unless AGENTAREA_SANDBOX_PROVIDER names an external provider, else "".
func (c Config) Builtin(builtinKind string) string {
	switch cmpOr(c.Provider, builtinKind) {
	case "kubernetes", "docker", "agentarea":
		return builtinKind
	}
	return ""
}

// Hook attaches to the provider runtime before the workspace wraps it.
type Hook func(runtime sandboxruntime.ManagedRuntime, provider string) error

// Deps are what app builds the plane over; the plane closes none of them.
type Deps struct {
	// Redis holds provider sessions, leases and fences.
	Redis *redis.Client
	// S3 is the object store of task workspaces and published artifacts.
	S3 *s3.Client
	// Kubernetes is the warm pool's cluster; required when the built-in is BuiltinKubernetes.
	Kubernetes builtin.Cluster
	// Out carries every outbound request, by destination.
	Out   netguard.Clients
	Hooks []Hook
	Log   *slog.Logger
}

// Plane is one opened sandbox.
type Plane struct {
	Provider  string
	cfg       Config
	runtime   sandboxruntime.ComposedRuntime
	artifacts *artifactstore.Repository
	kube      *builtin.Kubernetes
	managed   sandboxruntime.ManagedRuntime
	// leases are the sandboxes the manager leases from an external provider: saved and
	// deleted when their lease ends; nil for a built-in sandbox.
	leases leaseKeeper
	log    *slog.Logger
}

// leaseKeeper ends the leases of sandboxes no longer needed and reaps those that ended.
type leaseKeeper interface {
	ShortenLease(ctx context.Context, workspaceID, taskID string, ttl time.Duration) error
	ReapExpired(ctx context.Context, now time.Time) (int, error)
}

// Open builds the runtime. builtinKind is the built-in sandbox this process
// would run (BuiltinDocker, BuiltinKubernetes, or "" for none); it is also the
// provider when AGENTAREA_SANDBOX_PROVIDER is unset. The warm pool, the shared
// executor and OpenSandbox are reached as internal services; E2B-compatible
// providers and the object store as vendors.
func Open(cfg Config, builtinKind string, d Deps) (*Plane, error) {
	if d.Redis == nil || d.S3 == nil || d.Out == nil || d.Log == nil {
		return nil, errors.New("sandbox plane needs Redis, the object store, the outbound clients and a logger")
	}
	repo, err := workspace.NewRepository(cfg.Workspace, d.S3, s3.NewPresignClient(d.S3))
	if err != nil {
		return nil, fmt.Errorf("sandbox workspace repository: %w", err)
	}
	artifacts, err := artifactstore.New(artifactstore.ConfigFromWorkspace(cfg.Workspace), d.S3)
	if err != nil {
		return nil, fmt.Errorf("sandbox artifact store: %w", err)
	}
	p := &Plane{cfg: cfg, artifacts: artifacts, log: d.Log}
	internal, vendor := d.Out.Transport(netguard.Internal), d.Out.Transport(netguard.Vendor)
	executor := warmpool.Executor{Transport: internal, Secret: []byte(cfg.ActivationSecret)}

	var base sandboxruntime.ManagedRuntime
	switch cfg.Builtin(builtinKind) {
	case BuiltinDocker:
		base = builtin.NewDocker(cfg.ExecutorURL, cfg.AllowWeakIsolation, executor, d.Log.With("sandbox", "docker"))
	case BuiltinKubernetes:
		if p.kube, err = builtin.NewKubernetes(d.Kubernetes, cfg.Namespace, cfg.Runtime.Policy.TaskLeaseTTL, executor, d.Log.With("sandbox", "kubernetes")); err != nil {
			return nil, err
		}
		base = p.kube
	}
	limits := sandboxruntime.WorkspaceLimits{MaxFiles: cfg.Workspace.MaxFiles, MaxFileBytes: cfg.Workspace.MaxFileBytes, MaxBytes: cfg.Workspace.MaxBytes}
	provider := cmpOr(cfg.Provider, builtinKind)
	transport := vendor
	if provider == "opensandbox" {
		transport = internal
	}
	runtime, provider, err := sandboxruntime.New(base, d.Redis, provider, cfg.Runtime, limits, transport)
	if err != nil {
		return nil, fmt.Errorf("sandbox runtime: %w", err)
	}
	if keeper, ok := runtime.(interface {
		leaseKeeper
		SetTaskFileStore(sandboxruntime.TaskFileStore, *slog.Logger)
	}); ok {
		keeper.SetTaskFileStore(repo, d.Log.With("component", "sandbox-save"))
		p.leases = keeper
	}
	for _, hook := range d.Hooks {
		if err := hook(runtime, provider); err != nil {
			return nil, fmt.Errorf("sandbox runtime extension: %w", err)
		}
	}
	if p.runtime, err = sandboxruntime.NewWorkspaceRuntimeForProvider(runtime, cfg.Runtime.Workspace, repo, vendor); err != nil {
		return nil, fmt.Errorf("sandbox workspace runtime: %w", err)
	}
	p.Provider, p.managed = provider, runtime
	d.Log.Info("sandbox runtime configured", "provider", provider)
	return p, nil
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// Allocations samples an external provider's live inventory; nil for a
// built-in sandbox or a provider runtime that lists no allocations.
func (p *Plane) Allocations() usage.Sampler {
	switch p.Provider {
	case "kubernetes", "docker", "agentarea":
		return nil
	}
	inventory, ok := p.managed.(sandboxruntime.AllocationInventory)
	if !ok {
		return nil
	}
	return sandboxruntime.NewAllocationSampler(inventory, p.Provider)
}

// Routes mounts the sandbox control API on mux. artifacts attach to the
// published-artifact store before it serves.
func (p *Plane) Routes(mux *http.ServeMux, artifacts ...func(*artifactstore.Repository) error) error {
	h, err := httpapi.New(p.runtime, p.Exec, httpapi.SandboxPolicy{
		TaskIdleTTL: p.cfg.Runtime.Policy.TaskIdleTTL, MaxFileBytes: p.cfg.Workspace.MaxFileBytes,
	}, p.cfg.Secrets, p.log.With("component", "sandbox-api"))
	if err != nil {
		return fmt.Errorf("sandbox API: %w", err)
	}
	for _, attach := range artifacts {
		if err := attach(p.artifacts); err != nil {
			return fmt.Errorf("sandbox artifact store extension: %w", err)
		}
	}
	h.SetSandboxArtifactStore(p.artifacts)
	h.Routes(mux)
	return nil
}

func (p *Plane) placer() (*sandboxplacement.Registry, error) {
	placer, err := sandboxplacement.NewRegistry(sandboxplacement.Target{
		Executor:     p.runtime,
		Capabilities: sandboxplacement.Capabilities{Name: p.Provider, Region: p.cfg.Region},
	})
	if err != nil {
		return nil, fmt.Errorf("sandbox placement: %w", err)
	}
	return placer, nil
}

// Exec runs one command in this process: admitted by the execution policy, placed, and cut
// off at its timeout plus the completion grace. An error wrapping
// sandboxcontract.ErrNotStarted is a command that never began.
func (p *Plane) Exec(ctx context.Context, req sandboxcontract.ExecutionRequest) (*warmpool.ExecuteResponse, error) {
	if err := p.cfg.Exec.Admit(&req); err != nil {
		return nil, err
	}
	placer, err := p.placer()
	if err != nil {
		return nil, err
	}
	cmd := req.Command
	cmd.TaskID, cmd.WorkspaceID, cmd.WorkflowID = req.TaskID, req.WorkspaceID, req.WorkflowID
	ctx, cancel := context.WithTimeout(ctx, p.cfg.Exec.RunFor(cmd.TimeoutSeconds))
	defer cancel()
	return sandboxplacement.Run(ctx, placer, sandboxplacement.Constraints{}, cmd, p.log,
		slog.String("workflow_id", req.WorkflowID), slog.String("task_id", req.TaskID))
}

// GC deletes, every interval until ctx ends, the expired warm-pool task pods and the external
// provider's sandboxes whose lease ended, each saved first; it has nothing to do with neither.
func (p *Plane) GC(ctx context.Context) error {
	if (p.kube == nil && p.leases == nil) || p.cfg.TaskGCInterval <= 0 {
		<-ctx.Done()
		return nil
	}
	ticker := time.NewTicker(p.cfg.TaskGCInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case now := <-ticker.C:
			p.collect(ctx, now.UTC())
		}
	}
}

func (p *Plane) collect(ctx context.Context, now time.Time) {
	if p.kube != nil {
		deleted, err := p.kube.GetWarmPoolClient().DeleteExpiredTaskPods(ctx, now)
		if err != nil {
			p.log.Warn("sandbox task GC failed", "error", err)
		} else if deleted > 0 {
			p.log.Info("sandbox task GC deleted expired pods", "deleted", deleted)
		}
	}
	if p.leases != nil {
		reaped, err := p.leases.ReapExpired(ctx, now)
		if err != nil {
			p.log.Warn("a sandbox whose lease ended is kept: its files could not be saved, or it could not be paused, yet", "error", err)
		}
		if reaped > 0 {
			p.log.Info("sandboxes whose lease ended were saved and deleted", "deleted", reaped)
		}
	}
}

// TaskEvent shortens the lease of a sandbox its task no longer needs, from the facts the
// platform states on its task events: a task that ended, one awaiting a follow-up (to the
// follow-up grace) and a subtask whose files reached its parent. Without them a lease still
// ends on its own, and the sandbox is saved and deleted all the same.
func (p *Plane) TaskEvent(ctx context.Context, e events.IntegrationEvent) error {
	if p.leases == nil {
		return nil
	}
	task, ttl := e.Subject, time.Duration(0)
	// The event types are the runs module's (domain/events.go).
	switch e.Type {
	case "task.completed", "task.failed", "task.cancelled":
	case "task.awaiting_follow_up":
		ttl = p.cfg.Runtime.FollowUpGrace
	case "delegation.completed":
		task, _ = e.Data["child_task_id"].(string)
	default:
		return nil
	}
	workspaceID := e.Extensions["workspace"]
	if task == "" || workspaceID == "" {
		return nil
	}
	return p.leases.ShortenLease(ctx, workspaceID, task, ttl)
}
