package identity

import (
	"log/slog"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/service"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/store"
)

// WorkspaceOwners is who owns a workspace, read by other modules.
func (m *Module) WorkspaceOwners() api.WorkspaceOwners {
	return service.WorkspaceOwners{DB: m.d.DB, Store: store.Store{}}
}

// Memberships is whether someone belongs to a workspace, read from the database.
func (m *Module) Memberships() api.Memberships {
	return service.Memberships{Store: store.Store{}}
}

// WorkspaceArchive is whether a workspace is archived, read from the database.
func (m *Module) WorkspaceArchive() api.WorkspaceArchive {
	return service.WorkspaceArchive{Store: store.Store{}}
}

// MembershipRows is the graph migration that records a membership row for every graph member
// without one.
func MembershipRows(log *slog.Logger) authz.GraphMigration {
	if log == nil {
		log = slog.Default()
	}
	return service.MembershipRowsMigration(store.Store{}, time.Now, log)
}

// MemberRootAccess is the graph migration that has every existing member read the workspace's
// root project before members can be admitted to selected folders only.
func MemberRootAccess(log *slog.Logger) authz.GraphMigration {
	if log == nil {
		log = slog.Default()
	}
	return service.MemberRootAccessMigration(store.Store{}, log)
}

// MessengerLinks is the link handshake messenger bots run for their senders.
func (m *Module) MessengerLinks() api.MessengerLinks { return m.svc }
