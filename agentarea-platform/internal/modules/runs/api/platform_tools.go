package api

import (
	"context"
	"encoding/json"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
)

// RunStart is runs_start's arguments (RunCreate).
type RunStart struct {
	AgentID               string
	Description           string
	Parameters            map[string]any
	RequiresHumanApproval bool
	ProjectID             *string
	ScheduledAt           *string
	// Steps is a list of the agents module's TaskStep, run before AgentID; empty for none.
	Steps json.RawMessage
}

// RunStarted is runs_start's output.
type RunStarted struct {
	RunID       string  `json:"run_id"`
	Status      string  `json:"status"`
	ScheduledAt *string `json:"scheduled_at"`
}

// RunSummary is one entry of runs_list, its Title cut there: runs_get has the whole of it.
type RunSummary struct {
	RunID   string  `json:"run_id"`
	Title   string  `json:"title"`
	Status  string  `json:"status"`
	AgentID *string `json:"agent_id"`
	// CreatedAt is ISO 8601.
	CreatedAt string `json:"created_at"`
}

// RunDetail is runs_get's output; Provenance is TaskProvenance as JSON.
type RunDetail struct {
	RunSummary
	Query      string `json:"query"`
	Provenance any    `json:"provenance"`
}

// RunCommand is runs_send_command's arguments; BudgetUSD is the decimal text given.
type RunCommand struct {
	Command         string
	Message         *string
	MessageID       *string
	ModelInstanceID *string
	BudgetUSD       *string
}

// RunGrant is runs_continue_run's arguments; BudgetUSD is the decimal text given.
type RunGrant struct {
	Iterations, Tokens, ToolCalls int64
	BudgetUSD                     *string
}

// PendingEscalation is one entry of runs_list_pending_escalations.
type PendingEscalation struct {
	EscalationID string         `json:"escalation_id"`
	ToolName     string         `json:"tool_name"`
	ToolCallID   string         `json:"tool_call_id"`
	ToolArgs     map[string]any `json:"tool_args"`
}

// RunEventsPage is runs_get_events' output; each event is an ordered JSON object.
type RunEventsPage struct {
	Total  int64 `json:"total"`
	Events []any `json:"events"`
}

// RunArtifacts is runs_list_artifacts' output: each artifact the run
// published, signed for download without an AgentArea token, and the page
// that shows them.
type RunArtifacts struct {
	RunID     string        `json:"run_id"`
	WebURL    string        `json:"web_url"`
	Artifacts []RunArtifact `json:"artifacts"`
}

// RunArtifact is one published artifact; URL expires after ExpiresIn seconds.
type RunArtifact struct {
	ID          string  `json:"id"`
	Path        string  `json:"path"`
	Name        string  `json:"name"`
	Size        int64   `json:"size"`
	ContentType *string `json:"content_type"`
	SHA256      *string `json:"sha256"`
	URL         string  `json:"url"`
	ExpiresIn   int     `json:"expires_in"`
}

// PlatformRuns is what the platform runs toolset calls (tools/runs_toolset.py).
// Acting on an existing run (cancel through continue_run) needs the run's
// starter or a workspace admin; an escalation's named approvers may decide it.
// Every error's text is what the toolset reports.
type PlatformRuns interface {
	Start(ctx context.Context, c authn.Caller, in RunStart) (RunStarted, error)
	// List is the workspace's runs, newest first; agentID "" for any agent.
	List(ctx context.Context, c authn.Caller, agentID string, limit int) ([]RunSummary, error)
	Get(ctx context.Context, c authn.Caller, runID string) (RunDetail, error)
	Cancel(ctx context.Context, c authn.Caller, runID string) (bool, error)
	Retry(ctx context.Context, c authn.Caller, runID string) error
	Pause(ctx context.Context, c authn.Caller, runID string) (bool, error)
	Resume(ctx context.Context, c authn.Caller, runID string) (bool, error)
	SendInput(ctx context.Context, c authn.Caller, runID, inputRequestID string, answers map[string]any) (bool, error)
	SendCommand(ctx context.Context, c authn.Caller, runID string, cmd RunCommand) (bool, error)
	ResolveEscalation(ctx context.Context, c authn.Caller, runID, escalationID string, approved bool, comment string) (bool, error)
	ListPendingEscalations(ctx context.Context, c authn.Caller, runID string) ([]PendingEscalation, error)
	// ContinueRun answers a grant the run refused as {"accepted": false, "reason": ...}.
	ContinueRun(ctx context.Context, c authn.Caller, runID string, g RunGrant) (ContinueExecutionResult, error)
	Events(ctx context.Context, c authn.Caller, runID string, limit, offset int, eventType *string) (RunEventsPage, error)
	Artifacts(ctx context.Context, c authn.Caller, runID string, ttl time.Duration) (RunArtifacts, error)
}

// InboxItem is one run of inbox_list.
type InboxItem struct {
	ID          string  `json:"id"`
	AgentID     *string `json:"agent_id"`
	Description string  `json:"description"`
	Status      string  `json:"status"`
	CreatedAt   *string `json:"created_at"`
}

// HeldToolCall is one client tool call waiting on a person's approval.
type HeldToolCall struct {
	ID          string  `json:"id"`
	Connector   string  `json:"connector"`
	Tool        string  `json:"tool"`
	RequestedBy string  `json:"requested_by"`
	ClientName  *string `json:"client_name"`
	URL         string  `json:"url"`
	CreatedAt   string  `json:"created_at"`
	ExpiresAt   string  `json:"expires_at"`
}

// InboxPage is inbox_list's output.
type InboxPage struct {
	Items             []InboxItem    `json:"items"`
	Total             int64          `json:"total"`
	Page              int            `json:"page"`
	PageSize          int            `json:"page_size"`
	ToolCallApprovals []HeldToolCall `json:"tool_call_approvals"`
}

// InboxStatuses are the task statuses that wait on a person: an approval, an
// answer, or a prerequisite only they can supply. A finished or failed run asks
// nothing of anyone, so it stays in the task list.
func InboxStatuses() []string {
	return []string{"waiting_for_approval", "waiting_for_input", "blocked"}
}

// PlatformInbox is what the platform inbox toolset calls (tools/inbox_toolset.py).
type PlatformInbox interface {
	// List is the runs of the inbox statuses (status nil for all of them) and,
	// unless status names another, the pending held tool calls.
	List(ctx context.Context, c authn.Caller, status *string, agentID string, page, pageSize int) (InboxPage, error)
}
