package api

import (
	"context"
	"errors"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
)

// Tasks starts runs for other modules (TaskService.route_or_submit_task): a
// trigger firing, a channel message, a saved task definition.
type Tasks interface {
	// Submit routes a session follow-up into the live task it continues, or
	// stores the task under its resolved policy and starts its workflow.
	Submit(ctx context.Context, ws scope.Workspace, req TaskRequest) (TaskSubmitted, error)
	// Notify queues a notice into the run of a task while it runs.
	Notify(ctx context.Context, ws scope.Workspace, n RunNotice) (NoticeResult, error)
}

// WrittenByMetadataKey names the person who wrote the task's text themselves. Only a task
// they created with their own credential has it: not one a trigger, a definition, another
// agent or the model in one of their turns made in their name. A personal machine runs no other.
const WrittenByMetadataKey = "written_by_user"

// SenderStream marks a queued message a stream monitor wrote, not a person.
const SenderStream = "stream"

// SenderPlatform marks a message the run itself wrote to steer the model
// (an empty or cut-off reply); nobody sent it.
const SenderPlatform = "platform"

// RunNotice is what a monitor tells its run: Message, from the monitor MonitorID.
// Claim, when set, makes it go out at most once per event.
type RunNotice struct {
	TaskID, MonitorID, Message string
	// Stream is the name of the stream the event came from, for the transcript.
	Stream string
	Claim  FollowUpClaim
}

// NoticeResult: Delivered when the run took the notice, Ended when the task no
// longer runs and never will take one.
type NoticeResult struct {
	Delivered, Ended bool
}

// TaskRequest is a run to start. UserID is whom it acts for; Metadata is
// merged under the governance keys the run writes (created_via defaults to
// "api"); Parameters carry trigger_id, session, trigger_event and the rest.
type TaskRequest struct {
	TaskID                string
	AgentID               string
	Description           string
	Parameters            map[string]any
	UserID                string
	RequiresHumanApproval bool
	Metadata              map[string]any
	Provenance            TaskProvenance
	ScheduledAt           *time.Time
	// Claim, when set, makes a routed follow-up go out at most once per delivery.
	Claim FollowUpClaim
	// Attachments are workspace files the task receives as inputs/attachments/<Name>; a
	// follow-up routed into a running task adds them there and names them in its message.
	Attachments []TaskAttachment
	// Acceptance is the check of the run's result; nil for none.
	Acceptance *Acceptance
	// Steps are what the task is made of; nil for a task its agent does alone.
	Steps []TaskStep
}

// AcceptanceMetadataKey is the task metadata key a run's acceptance check is stored under.
const AcceptanceMetadataKey = "acceptance"

// Acceptance names the agent that checks a run's result and how many times the executor may
// continue after a failed check.
type Acceptance struct {
	AgentID string `json:"agent_id"`
	Repairs int    `json:"repairs"`
}

// Metadata is the acceptance as task metadata carries it.
func (a Acceptance) Metadata() map[string]any {
	return map[string]any{"agent_id": a.AgentID, "repairs": a.Repairs}
}

// TaskAttachment is a file of the workspace's files (Key) a task receives, with the digest and
// size the store recorded for it.
type TaskAttachment struct {
	Key, Name, SHA256, ContentType string
	Size                           int64
}

// TaskProvenance is why a task exists (TaskProvenance).
type TaskProvenance struct {
	OriginType, OriginID           string
	CorrelationID, CausationID     string
	ParentTaskID, TaskDefinitionID string
	SourceIdentity                 string
	Depth                          int
}

// FollowUpClaim records, before the signal, that a delivery goes to taskID;
// false when an earlier attempt already did. Release withdraws a claim whose
// signal did not go out.
type FollowUpClaim interface {
	Claim(ctx context.Context, taskID string) (bool, error)
	Release(ctx context.Context) error
}

// TaskSubmitted is the task the request landed in; Routed when a live task
// of its session took it as a follow-up.
type TaskSubmitted struct {
	TaskID      string
	Status      string
	ExecutionID string
	Routed      bool
}

// Refusals Submit returns, wrapped with Python's text.
var (
	ErrAgentNotFound      = errors.New("agent not found")
	ErrAgentArchived      = errors.New("agent archived")
	ErrModelNotConfigured = errors.New("agent model is not configured")
	ErrTaskPolicyRejected = errors.New("task policy rejected")
	ErrSpendCapReached    = errors.New("monthly spend cap reached")
	ErrTaskDispatchFailed = errors.New("task dispatch failed")
	// ErrTaskRefused is every *TaskRefusal.
	ErrTaskRefused = errors.New("task start refused")
)

// TaskRefusal is why the deployment's admission refused to start a task:
// Code is the answer's stable code, Detail what the caller reads.
type TaskRefusal struct {
	Code   string
	Detail string
}

func (r *TaskRefusal) Error() string { return r.Detail }

func (r *TaskRefusal) Is(target error) bool { return target == ErrTaskRefused }
