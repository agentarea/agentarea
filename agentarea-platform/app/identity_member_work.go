package app

import (
	"context"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	kevents "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/events"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	identityapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/api"
	identityservice "github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/service"
)

// lateMemberWork is what streams, connections and runs hold of a member, for identity's
// removal; all three are built after identity.
type lateMemberWork struct{ m *moduleSet }

var _ identityservice.MemberWork = lateMemberWork{}

func (w lateMemberWork) Count(ctx context.Context, ws scope.Workspace, userID string) (identityapi.MemberWork, error) {
	var out identityapi.MemberWork
	var err error
	if out.Triggers, out.StreamSources, err = w.m.streams.MemberWork().MemberWork(ctx, ws, userID); err != nil {
		return out, err
	}
	if out.LentConnections, err = w.m.connections.LentConnections(ctx, ws, userID); err != nil {
		return out, err
	}
	out.Runs, err = w.m.runsSurface.MemberRuns(ctx, ws, userID)
	return out, err
}

func (w lateMemberWork) Choose(ctx context.Context, s db.Session, userID, by, work string) error {
	return w.m.streams.MemberWork().RecordRemovalChoice(ctx, s, userID, by, work)
}

// outboxHandlers are the outbox relay's handlers by event type.
func (m *moduleSet) outboxHandlers() map[string][]kevents.OutboxHandler {
	name, onRemoval := m.membershipEndedHandlers()
	return map[string][]kevents.OutboxHandler{
		name:                               onRemoval,
		identityapi.WorkspaceArchivedEvent: {m.runsSurface.WorkspaceArchivedHandler(m.identity.WorkspaceArchive())},
	}
}

// membershipEndedHandlers are the outbox relay's handlers of a removal, in order: identity takes
// the membership out of the graph, then streams, connections and runs keep or stop the member's work.
func (m *moduleSet) membershipEndedHandlers() (string, []kevents.OutboxHandler) {
	name, onRemoval := m.identity.MembershipRemovalHandler()
	members := m.identity.Memberships()
	return name, []kevents.OutboxHandler{onRemoval, m.streams.MembershipEndedHandler(),
		m.connections.MembershipEndedHandler(members), m.runsSurface.MembershipEndedHandler(members)}
}
