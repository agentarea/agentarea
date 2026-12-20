// Package dataplanes is a workspace's own machines (ADR-0075): join tokens,
// the machines they admit, the socket each machine holds to the control plane,
// and the workspace's choice to run its MCP workloads there.
package dataplanes

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	ksecrets "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/secrets"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/handlers"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/service"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/store"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/tunnel"
	"github.com/agentarea/agentarea/agentarea-platform/internal/serve"
)

// Deps are what dataplanes needs from the kernel and app.
type Deps struct {
	DB    db.Database
	Graph service.Graph
	Redis redis.Cmdable
	// Limiter counts machines' joins.
	Limiter httpx.RateLimiter
	Config  Config
	// Secret authenticates one control-plane process to another
	// (AGENTAREA_MCP_GATEWAY_SECRET).
	Secret string
	// Forward reaches other control-plane processes.
	Forward http.RoundTripper
	// Workspace admits the caller into /v1/workspaces/{workspace}.
	Workspace func(http.Handler) http.Handler
	// Secrets binds the workspace's secret catalog to the caller of a
	// registry credential write; the roles that serve no management API leave it nil.
	Secrets func(ws scope.Workspace, actor ksecrets.Actor) SecretUse
	// SecretValue reads a registry credential's secret when a workload starts.
	SecretValue func(ctx context.Context, workspaceID, secretID string) (string, error)
	Now         func() time.Time
	Log         *slog.Logger
}

// SecretUse is the secret catalog a registry credential write needs.
type SecretUse = service.SecretUse

// Module is dataplanes, constructed once per process.
type Module struct {
	d        Deps
	svc      *service.Service
	registry *tunnel.Registry

	mu        sync.Mutex
	lifecycle api.Lifecycle
}

// New constructs the module.
func New(d Deps) (*Module, error) {
	if d.DB == nil || d.Graph == nil || d.Redis == nil || d.Limiter == nil {
		return nil, errors.New("dataplanes needs a database, the graph, Redis and a rate limiter")
	}
	if d.Config.MaxMachines < 1 {
		return nil, errors.New("dataplanes needs a cap of at least one machine a workspace")
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	d.Log = d.Log.With("module", "dataplanes")
	m := &Module{d: d}
	reg, err := tunnel.NewRegistry(tunnel.RegistryConfig{
		Leases: tunnel.RedisLeases{RDB: d.Redis}, Self: d.Config.TunnelURL, Secret: d.Secret, Forward: d.Forward,
		LeaseTTL: LeaseTTL, LostGrace: LeaseTTL, Log: d.Log,
		Alive:     func(ctx context.Context, s tunnel.Socket) error { return m.svc.Alive(ctx, s.WorkspaceID, s.MachineID) },
		Connected: m.connected,
		Lost:      m.lost,
	})
	if err != nil {
		return nil, err
	}
	m.registry = reg
	m.svc = service.New(service.Deps{DB: d.DB, Store: store.Store{}, Graph: d.Graph, Links: reg, MaxMachines: d.Config.MaxMachines, Secrets: d.Secrets, SecretValue: d.SecretValue,
		Now: d.Now, Log: d.Log})
	return m, nil
}

// Name is the module's name in the role table.
func (*Module) Name() string { return "dataplanes" }

// Machines is where workspaces' workloads run.
func (m *Module) Machines() api.Machines { return m.svc }

// Transport reaches a machine's host API (api.BaseURL) through its socket
// and sends every other request to next.
func (m *Module) Transport(next http.RoundTripper) http.RoundTripper { return m.registry.Transport(next) }

// Attach is told when a machine connects and when it is lost; the MCP
// runtime, built after the module, attaches before the process serves.
func (m *Module) Attach(l api.Lifecycle) {
	m.mu.Lock()
	m.lifecycle = l
	m.mu.Unlock()
}

func (m *Module) attached() api.Lifecycle {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.lifecycle
}

func (m *Module) connected(ctx context.Context, id string) {
	if l := m.attached(); l != nil {
		if err := l.Connected(ctx, id); err != nil {
			m.d.Log.ErrorContext(ctx, "could not reconcile a connected data plane", "dataplane_id", id, "error", err)
		}
	}
}

func (m *Module) lost(ctx context.Context, id string) {
	if l := m.attached(); l != nil {
		if err := l.Lost(ctx, id); err != nil {
			m.d.Log.ErrorContext(ctx, "could not release the workloads of a lost data plane", "dataplane_id", id, "error", err)
		}
	}
}

// MachineRoutes registers join, and where this process holds sockets,
// connect and the forward, on a standard library mux (the mcp role's).
func (m *Module) MachineRoutes(mux *http.ServeMux) {
	handlers.Machines{Svc: m.svc, Registry: m.registry, Limiter: m.d.Limiter, Log: m.d.Log}.Handle(handlers.MuxRoutes{M: mux})
}

// Serve is the module's HTTP surface on the API.
func (m *Module) Serve() serve.Module {
	return serve.Module{
		Name:   m.Name(),
		Errors: handlers.MapError,
		Mount: func(rt serve.Routes) error {
			handlers.Mount(rt.Mux.Chi(), rt.Errors, m.d.Workspace, handlers.New(m.svc))
			handlers.Machines{Svc: m.svc, Registry: m.registry, Limiter: m.d.Limiter, Log: m.d.Log}.Handle(handlers.ChiRoutes{R: rt.Mux.Chi()})
			return nil
		},
	}
}
