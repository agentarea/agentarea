package api

import (
	"fmt"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/events"
)

// MembershipEndedEvent is the outbox event a member's removal queues; identity takes the
// membership out of the graph and streams, connections and runs act on the remover's choice.
const (
	MembershipEndedEvent = "workspace.membership.ended"
	MembershipAggregate  = "workspace_membership"
)

// What the remover chose for everything the member owns: keep it running as it is, or stop it.
const (
	WorkKeep = "keep"
	WorkStop = "stop"
)

// MembershipEnded is a MembershipEndedEvent's data. An event queued before removals carried the
// choice has Work WorkKeep and no RemovedBy. A handler acts only while the membership is still
// ended (Memberships.Belongs is false), and only on what the member created at or before
// OccurredAt, when the removal was queued.
type MembershipEnded struct {
	EventID     string
	WorkspaceID string
	UserID      string
	Work        string
	RemovedBy   string
	OccurredAt  time.Time
}

// MembershipEndedOf reads e's data; an error when it names no workspace or user, or a choice
// other than keep or stop.
func MembershipEndedOf(e events.Envelope) (MembershipEnded, error) {
	ws, _ := e.Data["workspace_id"].(string)
	user, _ := e.Data["user_id"].(string)
	if ws == "" || user == "" {
		return MembershipEnded{}, fmt.Errorf("%s %s: workspace_id and user_id are required", MembershipEndedEvent, e.EventID)
	}
	work, _ := e.Data["work"].(string)
	switch work {
	case "":
		work = WorkKeep
	case WorkKeep, WorkStop:
	default:
		return MembershipEnded{}, fmt.Errorf("%s %s: work %q is neither %s nor %s", MembershipEndedEvent, e.EventID, work, WorkKeep, WorkStop)
	}
	by, _ := e.Data["removed_by"].(string)
	return MembershipEnded{EventID: e.EventID, WorkspaceID: ws, UserID: user, Work: work, RemovedBy: by, OccurredAt: e.Timestamp.UTC()}, nil
}

// MembershipEndedData is the event data of a removal of userID from workspaceID by removedBy.
func MembershipEndedData(workspaceID, userID, work, removedBy string) map[string]any {
	return map[string]any{
		"workspace_id": workspaceID, "user_id": userID, "work": work, "removed_by": removedBy,
		"aggregate_id": userID, "aggregate_type": MembershipAggregate,
	}
}

// MemberWork is what a member owns in a workspace that their removal keeps running or stops.
type MemberWork struct {
	// Triggers are their active triggers; StreamSources the stream sources they added that run.
	Triggers      int
	StreamSources int
	// LentConnections are their personal connections lent to at least one agent.
	LentConnections int
	// Runs are the runs they started that have not finished.
	Runs int
}
