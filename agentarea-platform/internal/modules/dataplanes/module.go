// Package dataplanes is a workspace's own machines (ADR-0075): join tokens,
// the machines they admit, the socket each machine holds to the control
// plane, and which machine an MCP connection may name to run on (ADR-0077).
package dataplanes

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	ksecrets "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/secrets"
	agentsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/handlers"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/service"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/store"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/tunnel"
	runsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/serve"
)

// Deps are what dataplanes needs from the kernel and app.
type Deps struct {
	// Blocks refuses the join tokens of a person an operator shut out.
	Blocks authn.Blocks
	DB     db.Database
	Graph  service.Graph
	Redis  redis.Cmdable
	// Clients unbinds the harness clients of a machine its workspace revokes (agents).
	Clients agentsapi.MachineClients
	// Limiter counts machines' joins.
	Limiter httpx.RateLimiter
	Config  Config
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
type SecretUse = service.SecretUse // pragma: allowlist secret

// Module is dataplanes, constructed once per process.
type Module struct {
	d        Deps
	svc      *service.Service
	registry *tunnel.Registry

	mu        sync.Mutex
	lifecycle api.Lifecycle
	holder    api.Holder
}

// New constructs the module. Without a tunnel secret the deployment has no
// data planes: the module needs only the database, mounts no machine route,
// and serves its management API refusing to admit machines.
func New(d Deps) (*Module, error) {
	if d.DB == nil {
		return nil, errors.New("dataplanes needs a database")
	}
	if d.Config.MaxMachines < 1 {
		return nil, errors.New("dataplanes needs a cap of at least one machine a workspace")
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	d.Log = d.Log.With("module", "dataplanes")
	m := &Module{d: d}
	sd := service.Deps{DB: d.DB, Store: store.Store{}, Graph: d.Graph, Blocks: d.Blocks, Clients: d.Clients, MaxMachines: d.Config.MaxMachines, Only: d.Config.Workspaces, Reconnect: LeaseTTL/3 + LeaseTTL, CapacityFresh: LeaseTTL, Secrets: d.Secrets, SecretValue: d.SecretValue,
		Now: d.Now, Log: d.Log}
	if !d.Config.Enabled() {
		d.Log.Info("data planes are off on this deployment: AGENTAREA_MCP_TUNNEL_SECRET is unset")
		sd.Links, sd.Off = noSockets{}, true
		m.svc = service.New(sd)
		return m, nil
	}
	if d.Graph == nil || d.Blocks == nil || d.Redis == nil || d.Limiter == nil {
		return nil, errors.New("data planes need the graph, the block list, Redis and a rate limiter")
	}
	reg, err := tunnel.NewRegistry(tunnel.RegistryConfig{
		Leases: tunnel.RedisLeases{RDB: d.Redis}, Self: d.Config.TunnelURL, Secret: d.Config.TunnelSecret, Forward: d.Forward,
		LeaseTTL: LeaseTTL, LostGrace: LeaseTTL, Log: d.Log,
		Alive:     m.alive,
		Connected: m.connected,
		Lost:      m.lost,
	})
	if err != nil {
		return nil, err
	}
	m.registry = reg
	sd.Links = reg
	m.svc = service.New(sd)
	return m, nil
}

// noSockets are the machine sockets of a deployment without data planes: none.
type noSockets struct{}

func (noSockets) Connected(context.Context, []string) (map[string]bool, error) {
	return map[string]bool{}, nil
}

func (noSockets) Disconnect(context.Context, string) error { return nil }

// Enabled is a deployment with data planes.
func (m *Module) Enabled() bool { return m.registry != nil }

// Name is the module's name in the role table.
func (*Module) Name() string { return "dataplanes" }

// Machines answers whether a workload may go to a machine.
func (m *Module) Machines() api.Machines { return m.svc }

// Choices is which machine a connection may name.
func (m *Module) Choices() api.Choices { return m.svc }

// Transport reaches a machine's host API (api.BaseURL) through its socket
// and sends every other request to next.
func (m *Module) Transport(next http.RoundTripper) http.RoundTripper {
	return m.registry.Transport(next)
}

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

// Hold is told each time this process starts holding a machine's socket;
// the machine harness host, built after the module, sets it before the process serves.
func (m *Module) Hold(h api.Holder) {
	m.mu.Lock()
	m.holder = h
	m.mu.Unlock()
}

// UseClients sets the harness clients a revoked machine unbinds (agents, built after the module).
func (m *Module) UseClients(c agentsapi.MachineClients) { m.svc.UseClients(c) }

// UseTurns sets what fails the turns of the clients a revoked machine unbinds (runs, built after the module).
func (m *Module) UseTurns(t runsapi.ClientTurns) { m.svc.UseTurns(t) }

// Hosts reports whether this process holds machines' sockets.
func (m *Module) Hosts() bool { return m.registry != nil && m.registry.Hosts() }

// Identities are the workspaces' machines by id and by key.
func (m *Module) Identities() api.Identities { return m.svc }

// BoundMachines reads the machine a client is bound to, in the binding's transaction.
func (m *Module) BoundMachines() api.BoundMachines { return m.svc }

// capacityWait bounds asking a machine its capacity at a lease renewal.
const capacityWait = 5 * time.Second

// alive records, at a lease renewal, that a machine's socket lives and the
// capacity it reports now.
func (m *Module) alive(ctx context.Context, s tunnel.Socket) error {
	return m.svc.Alive(ctx, s.WorkspaceID, s.MachineID, m.capacity(ctx, s.MachineID))
}

// capacity is what machine id reports of its memory now; nil when it did not
// answer, or is a version that reports none.
func (m *Module) capacity(ctx context.Context, id string) *api.Capacity {
	ctx, cancel := context.WithTimeout(ctx, capacityWait)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, api.BaseURL(id)+api.CapacityPath, nil)
	if err != nil {
		m.d.Log.ErrorContext(ctx, "could not build a data plane capacity request", "dataplane_id", id, "error", err)
		return nil
	}
	resp, err := m.registry.Transport(http.DefaultTransport).RoundTrip(req)
	if err != nil {
		m.d.Log.WarnContext(ctx, "a data plane did not report its capacity", "dataplane_id", id, "error", err)
		return nil
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound {
		m.d.Log.DebugContext(ctx, "a data plane of an older version reports no capacity", "dataplane_id", id)
		return nil
	}
	var c api.Capacity
	if resp.StatusCode != http.StatusOK {
		m.d.Log.WarnContext(ctx, "a data plane refused to report its capacity", "dataplane_id", id, "status", resp.StatusCode)
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxCapacityBytes)).Decode(&c); err != nil || !c.Sane() {
		m.d.Log.WarnContext(ctx, "a data plane reported an unreadable capacity", "dataplane_id", id, "error", err)
		return nil
	}
	return &c
}

const maxCapacityBytes = 4 << 10

func (m *Module) connected(ctx context.Context, s tunnel.Socket, done <-chan struct{}, through http.RoundTripper) {
	m.mu.Lock()
	h := m.holder
	m.mu.Unlock()
	if h != nil {
		h.Held(ctx, api.Held{WorkspaceID: s.WorkspaceID, MachineID: s.MachineID, Done: done, Transport: through})
	}
	d, found, err := m.svc.Machine(ctx, s.WorkspaceID, s.MachineID)
	if err != nil {
		m.d.Log.ErrorContext(ctx, "could not read the roles of a connected data plane", "dataplane_id", s.MachineID, "error", err)
		return
	}
	if found && !d.Has(api.RoleMCP) {
		return
	}
	if l := m.attached(); l != nil {
		if err := l.Connected(ctx, s.WorkspaceID, s.MachineID); err != nil {
			m.d.Log.ErrorContext(ctx, "could not reconcile a connected data plane", "dataplane_id", s.MachineID, "error", err)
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
// connect and the forward, on a standard library mux (the mcp role's); none
// without data planes.
func (m *Module) MachineRoutes(mux *http.ServeMux) {
	if !m.Enabled() {
		return
	}
	handlers.Machines{Svc: m.svc, Registry: m.registry, Limiter: m.d.Limiter, Log: m.d.Log}.Handle(handlers.MuxRoutes{M: mux})
}

// Serve is the module's HTTP surface on the API.
func (m *Module) Serve() serve.Module {
	return serve.Module{
		Name:   m.Name(),
		Errors: handlers.MapError,
		Mount: func(rt serve.Routes) error {
			handlers.Mount(rt.Mux.Chi(), rt.Errors, m.d.Workspace, handlers.New(m.svc))
			if !m.Enabled() {
				return nil
			}
			handlers.Machines{Svc: m.svc, Registry: m.registry, Limiter: m.d.Limiter, Log: m.d.Log}.Handle(handlers.ChiRoutes{R: rt.Mux.Chi()})
			return nil
		},
	}
}

// MachinesJoinedBy is every live machine, of any workspace, that joined with a token userID made,
// for an operator's command, which runs without the module.
func MachinesJoinedBy(ctx context.Context, d db.Database, userID string) ([]domain.Dataplane, error) {
	q, done, err := d.Global().Read(ctx)
	if err != nil {
		return nil, err
	}
	defer done()
	return store.Store{}.MachinesJoinedBy(ctx, q, userID)
}
