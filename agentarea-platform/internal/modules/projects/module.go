// Package projects is the projects module: projects and what they group: agents, skills, MCP instances.
package projects

import (
	"log/slog"
	"net/http"
	"time"

	kauthz "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	catalogapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/catalog/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/projects/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/projects/handlers"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/projects/service"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/projects/store"
	"github.com/agentarea/agentarea/agentarea-platform/internal/serve"
)

// Deps are what projects needs from other modules and the kernel, as interfaces
// declared in its service/deps.go; app passes them in (rule 2).
type Deps struct {
	DB          db.Database
	Agents      service.Agents
	Connections service.Connections
	Apps        service.Apps
	// Graph holds the folders' tuples: required.
	Graph service.Graph
	Log   *slog.Logger
	// Files is the sandbox's store; nil leaves the five file routes unmounted.
	Files service.Files
	// Activity dates each folder's last file change; nil leaves it undated.
	Activity service.FileActivity
	// APIURL is AGENTAREA_API_URL.
	APIURL string
	// Workspace admits the caller into /v1/workspaces/{workspace} and puts
	// it in the request context (authn.CallerFrom).
	Workspace func(http.Handler) http.Handler
	Now       func() time.Time
}

// Module is projects, constructed once per process; a role picks which of its
// parts run.
type Module struct {
	d   Deps
	svc *service.Service
}

// New constructs the module.
func New(d Deps) *Module {
	return &Module{d: d, svc: service.New(service.Deps{
		DB: d.DB, Store: store.Projects{}, Agents: d.Agents, Connections: d.Connections, Apps: d.Apps, Graph: d.Graph, Log: d.Log,
		Files: d.Files, Activity: d.Activity, APIURL: d.APIURL, Now: d.Now,
	})}
}

// Lookup is what other modules read about projects.
func (m *Module) Lookup() api.Lookup { return m.svc }

// Bundles is what a bundle deploy reads and writes of projects.
func (m *Module) Bundles() catalogapi.BundleProjects { return service.BundleProjects{S: m.svc} }

// FolderObjects is the graph migration that records the projects that exist.
func FolderObjects(log *slog.Logger) kauthz.GraphMigration {
	return service.FolderObjectsMigration(store.Projects{}, log)
}

// Folders is what the access routes read of the workspace's projects.
func (m *Module) Folders() api.Folders { return service.Folders{S: m.svc} }

// RunInstructions is what a run reads of its project's instructions.
func (m *Module) RunInstructions() api.RunInstructions { return m.svc }

// Name is the module's name in the role table.
func (*Module) Name() string { return "projects" }

// Serve is the module's HTTP surface.
func (m *Module) Serve() serve.Module {
	return serve.Module{
		Name:   m.Name(),
		Errors: handlers.MapError,
		Mount: func(rt serve.Routes) error {
			handlers.Mount(rt.Mux.Chi(), rt.Errors, m.d.Workspace, handlers.New(m.svc), m.d.Files != nil)
			return nil
		},
	}
}
