package domain

import "time"

// Artifact event actions and actor types (artifacts/audit.py).
const (
	ActionCreated  = "created"
	ActionModified = "modified"
	ActionDeleted  = "deleted"
	ActionArchived = "archived"
	ActionMoved    = "moved"
	ActionRestored = "restored"

	ActorUser  = "user"
	ActorAgent = "agent"
)

// ArtifactEvent is one artifact_events row.
type ArtifactEvent struct {
	Path      string
	Action    string
	ActorType string
	CreatedBy string
	AgentID   *string
	TaskID    *string
	// Reason is why, when whoever changed the file said so.
	Reason *string
	// PreviousPath is the archived version this change replaced; nil when it replaced none.
	PreviousPath *string
	CreatedAt    time.Time
}
