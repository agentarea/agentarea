package projects

import (
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/projects/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/projects/handlers"
)

// PlatformProjects is what the platform projects toolset calls.
func (m *Module) PlatformProjects() api.PlatformProjects { return handlers.PlatformTools{Svc: m.svc} }

// FolderAccess checks a caller's access to one folder, as its REST routes do.
func (m *Module) FolderAccess() api.FolderAccess { return handlers.PlatformTools{Svc: m.svc} }
