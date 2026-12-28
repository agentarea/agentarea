package runs

import (
	"context"
	"log/slog"
	"reflect"
	"strings"

	"github.com/redis/go-redis/v9"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/analytics"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/blob"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/events"
	agentsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/api"
	dataplanesapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
	identityapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/api"
	projectsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/projects/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/handlers"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/runner"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/service"
	"github.com/agentarea/agentarea/agentarea-platform/internal/serve"
)

// RunnerDeps are what a harness client's runner socket and its task file route need; app passes them in.
type RunnerDeps struct {
	DB db.Database
	// Machines authenticates machines and reads their roles (dataplanes).
	Machines dataplanesapi.Identities
	Clients  agentsapi.RunnerClients
	// Projects is what the projects tell the agents that work in them.
	Projects projectsapi.RunInstructions
	// Graph decides whether who bound a client to a machine still manages it.
	Graph  authz.Checker
	Slugs  identityapi.WorkspaceSlugs
	Broker events.Broker
	// Redis keeps the runners' presence.
	Redis redis.Cmdable
	// Files is the default bucket, where a runner's task files go.
	Files blob.Store
	// Artifacts publishes a runner's outputs/ as its task's artifacts (sandbox).
	Artifacts runner.Artifacts
	// FileStoreHost is the platform file store's host, which every runner turn may reach.
	FileStoreHost string
	// Store is the files of the task a subtask works on (sandbox).
	Store   runner.Store
	Workers runner.Workers
	// Tokens and Live are nil without AGENTAREA_MCP_GATEWAY_SECRET; the routes are then unmounted.
	Tokens authn.TurnTokens
	Live   authn.LiveTurns
	// Entitlement gates each turn on the workspace's plan; nil gates none.
	Entitlement service.EntitlementGate
	Counter     analytics.Counter
	Log         *slog.Logger
}

// NewRunnerPresence is which clients' runners are connected, read from the keys their sockets keep in rdb.
func NewRunnerPresence(rdb redis.Cmdable) api.RunnerPresence { return runner.RedisPresence{RDB: rdb} }

// RunnerSurface is PUT /v1/runner/tasks/{id}/files/* and, in the process holding machines'
// sockets, the runner sockets of the harness clients bound to them (ADR-0076).
type RunnerSurface struct{ d RunnerDeps }

// NewRunnerSurface constructs the runner routes.
func NewRunnerSurface(d RunnerDeps) *RunnerSurface { return &RunnerSurface{d: d} }

func absent(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	return rv.Kind() == reflect.Pointer && rv.IsNil()
}

// Missing names the ports the task file route lacks.
func (m *RunnerSurface) Missing() []string {
	d := m.d
	return missing([]port{
		{"database", d.DB}, {"machines (dataplanes)", d.Machines}, {"runner clients (agents)", d.Clients},
		{"harness files bucket", d.Files}, {"task artifacts (sandbox)", d.Artifacts}, {"task store (sandbox)", d.Store},
		{"live turns", d.Live},
	})
}

// hostMissing names the ports the runner sockets lack.
func (m *RunnerSurface) hostMissing() []string {
	d := m.d
	return missing([]port{
		{"database", d.DB}, {"machines (dataplanes)", d.Machines}, {"runner clients (agents)", d.Clients}, {"project instructions (projects)", d.Projects}, {"authorization graph", d.Graph}, {"workspace slugs (identity)", d.Slugs},
		{"broker", d.Broker}, {"redis", d.Redis}, {"temporal workers", d.Workers},
		{"turn tokens (AGENTAREA_MCP_GATEWAY_SECRET)", d.Tokens}, {"live turns", d.Live},
	})
}

type port struct {
	name string
	v    any
}

func missing(ports []port) []string {
	var out []string
	for _, p := range ports {
		if absent(p.v) {
			out = append(out, p.name)
		}
	}
	return out
}

// Serve mounts the runner routes when every port is present.
func (m *RunnerSurface) Serve() serve.Module {
	return serve.Module{
		Name:   "runs runner",
		Errors: handlers.MapError,
		Mount: func(rt serve.Routes) error {
			log := m.d.Log
			if log == nil {
				log = slog.Default()
			}
			if missing := m.Missing(); len(missing) > 0 {
				log.Warn("Runner routes are not mounted", "missing", strings.Join(missing, ", "))
				return nil
			}
			runner.Mount(rt.Mux.Chi(), rt.Errors, m.deps(log))
			return nil
		},
	}
}

func (m *RunnerSurface) deps(log *slog.Logger) runner.Deps {
	d := m.d
	var plan func(context.Context, string, string) error
	if d.Entitlement != nil {
		plan = func(ctx context.Context, workspaceID, agentID string) error {
			return service.GateRunnerTurn(ctx, d.Entitlement, d.Counter, workspaceID, agentID)
		}
	}
	return runner.Deps{
		Tasks: runner.StoreTasks{DB: d.DB}, Machines: d.Machines, Clients: d.Clients, Projects: d.Projects, Graph: d.Graph, Slugs: d.Slugs, Broker: d.Broker,
		Presence: runner.RedisPresence{RDB: d.Redis}, Files: d.Files, Artifacts: d.Artifacts, Store: d.Store, FileStoreHost: d.FileStoreHost, Workers: d.Workers,
		Tokens: d.Tokens, Live: d.Live, Plan: plan, Log: log.With("component", "runner"),
	}
}

// Host opens the runner sockets of the harness clients bound to each machine whose socket this
// process holds; nil, with the missing ports logged, when a port is missing.
func (m *RunnerSurface) Host() dataplanesapi.Holder {
	log := m.d.Log
	if log == nil {
		log = slog.Default()
	}
	if missing := m.hostMissing(); len(missing) > 0 {
		log.Warn("Machines' harness turns are not served here", "missing", strings.Join(missing, ", "))
		return nil
	}
	return runner.NewHost(m.deps(log))
}
