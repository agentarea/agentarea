package runs

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/durable"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/events"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/lifecycle"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"

	governanceapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/governance/api"
	identityapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/handlers"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/service"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/store"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/workflows"
	"github.com/agentarea/agentarea/agentarea-platform/internal/serve"
)

// SurfaceDeps are what the runs HTTP surface needs; app passes them in.
type SurfaceDeps struct {
	// Service's Executor is left nil: Durable supplies it when a route first needs it.
	Service service.SurfaceDeps
	Durable ExecutorSource
	// Audit is governance's writer; nil leaves the approval decision unmounted
	// and refuses task creation.
	Audit governanceapi.AuditWriter
	// Workspace admits the caller into /v1/workspaces/{workspace}.
	Workspace func(http.Handler) http.Handler
	// Principal admits a caller on a route that acts on no single workspace,
	// and Enter admits it into one workspace it reaches; the /v1/me routes
	// need both.
	Principal func(http.Handler) http.Handler
	Enter     service.EnterFunc
	// AgentQueue is AGENTAREA_TEMPORAL_QUEUE, read when a run starts.
	AgentQueue func() string
}

// Surface is the runs module's HTTP surface, built once per serve process.
type Surface struct {
	d SurfaceDeps
	s *service.Surface
}

// NewSurface constructs the surface.
func NewSurface(d SurfaceDeps) *Surface {
	if d.Service.Executor == nil && d.Durable != nil {
		d.Service.Executor = lazyExecutor{d.Durable}
	}
	if d.Service.Executor != nil && d.AgentQueue != nil {
		l := runStarter{exec: d.Service.Executor, queue: d.AgentQueue, now: d.Service.Now}
		if d.Service.Launcher == nil {
			d.Service.Launcher = l
		}
		if d.Service.Resumer == nil {
			d.Service.Resumer = l
		}
	}
	d.Service.Audit = d.Audit
	return &Surface{d: d, s: service.NewSurface(d.Service)}
}

// Tasks starts runs for other modules (route_or_submit_task).
func (m *Surface) Tasks() api.Tasks { return m.s }

// MayActOnTask is nil when the caller in ctx may act on a task of its workspace.
func (m *Surface) MayActOnTask(ctx context.Context, taskID string) error {
	return m.s.MayActOnTask(ctx, taskID)
}

// StreamHub is the task events hub the task streams read; a process that
// serves them runs it.
func (m *Surface) StreamHub() lifecycle.Component {
	return lifecycle.Loop("task events hub", m.s.RunStreamHub)
}

// Serve is the module's HTTP surface.
func (m *Surface) Serve() serve.Module {
	return serve.Module{
		Name:   "runs",
		Errors: handlers.MapError,
		Mount: func(rt serve.Routes) error {
			handlers.Mount(rt.Mux.Chi(), rt.Errors, m.d.Workspace, m.d.Principal, handlers.New(m.s, m.d.Audit, m.d.Enter))
			return nil
		},
	}
}

// runStarter starts a task's workflow on the agent queue named when it starts.
type runStarter struct {
	exec  durable.Executor
	queue func() string
	now   func() time.Time
}

func (r runStarter) launcher() workflows.Launcher {
	return workflows.Launcher{Exec: r.exec, Queue: r.queue(), Now: r.now}
}

func (r runStarter) Launch(ctx context.Context, workspaceID string, t store.StoredTask) (service.Launched, error) {
	return r.launcher().Launch(ctx, workspaceID, t)
}

// Resume is TemporalTaskManager.resume_task: a new run of the task's
// workflow picking the conversation up where the log ends.
func (r runStarter) Resume(ctx context.Context, workspaceID string, t store.StoredTask, sp service.ResumeSpec) error {
	queue := r.queue()
	if queue == "" {
		return errors.New("resuming a run needs the agent queue")
	}
	meta := map[string]any{}
	for k, v := range t.Metadata {
		if k != "conversation_resume" {
			meta[k] = v
		}
	}
	t.Metadata = meta
	req, err := workflows.RunRequestFromTask(workspaceID, t)
	if err != nil {
		return err
	}
	req.Resume = &workflows.RunResume{
		Snapshot: workflows.ResumeSnapshot{
			NextSeq: sp.NextSeq, CurrentIteration: sp.CurrentIteration, ToolCallsUsed: sp.ToolCallsUsed,
			TokensUsed: sp.TokensUsed, LastPromptTokens: sp.LastPromptTokens,
		},
		TotalCost: sp.TotalCost, OwnCost: sp.OwnCost, LLMCost: sp.LLMCost,
		SystemPromptMissing: sp.SystemPromptMissing, Retry: sp.Retry,
	}
	opts := durable.StartOptions{TaskQueue: queue, RetryAttempts: 1}
	if sp.Message != nil {
		sender := make(map[string]string, len(sp.Sender))
		for k, v := range sp.Sender {
			sender[k] = fmt.Sprint(v)
		}
		req.Resume.Reopened = &workflows.QueuedMessage{Content: *sp.Message, Sender: sender}
		opts.StartSignal = api.SignalWorkflowCommand
		opts.StartSignalArgs = []any{api.WorkflowCommandSignal{Command: api.CommandQueueMessage, Payload: map[string]any{"message": *sp.Message, "sender": sp.Sender}}}
	}
	_, err = r.exec.Start(ctx, api.WorkflowAgentExecution, workflows.TaskWorkflowID(t.ID), []any{req}, opts)
	return err
}

// ExecutorSource is the process's Temporal client, opened before routes are served.
type ExecutorSource interface {
	Executor() durable.Executor
}

// lazyExecutor asks the source for its executor on each call, so the
// surface can be built before the client is opened.
type lazyExecutor struct{ src ExecutorSource }

func (l lazyExecutor) Start(ctx context.Context, workflow, workflowID string, args []any, opts durable.StartOptions) (string, error) {
	return l.src.Executor().Start(ctx, workflow, workflowID, args, opts)
}
func (l lazyExecutor) Status(ctx context.Context, workflowID string) (durable.Result, error) {
	return l.src.Executor().Status(ctx, workflowID)
}
func (l lazyExecutor) Cancel(ctx context.Context, workflowID string) error {
	return l.src.Executor().Cancel(ctx, workflowID)
}
func (l lazyExecutor) Wait(ctx context.Context, workflowID string, timeout time.Duration) (durable.Result, error) {
	return l.src.Executor().Wait(ctx, workflowID, timeout)
}
func (l lazyExecutor) Signal(ctx context.Context, workflowID, signal string, args ...any) error {
	return l.src.Executor().Signal(ctx, workflowID, signal, args...)
}
func (l lazyExecutor) Query(ctx context.Context, workflowID, query string, out any, args ...any) error {
	return l.src.Executor().Query(ctx, workflowID, query, out, args...)
}
func (l lazyExecutor) Update(ctx context.Context, workflowID, update string, out any, args ...any) error {
	return l.src.Executor().Update(ctx, workflowID, update, out, args...)
}

// MemberRuns is how many runs a member started in ws that have not finished.
func (m *Surface) MemberRuns(ctx context.Context, ws scope.Workspace, userID string) (int, error) {
	return m.s.MemberRuns(ctx, ws, userID)
}

// MembershipEndedHandler acts on a removal from the outbox (workspace.membership.ended): with
// stop, every run the member started before the removal that has not finished is cancelled,
// unless members says the removal no longer stands (they are back, or were removed again since).
func (m *Surface) MembershipEndedHandler(members identityapi.Memberships) events.OutboxHandler {
	return func(ctx context.Context, sess db.Session, e events.Envelope) error {
		ended, err := identityapi.MembershipEndedOf(e)
		if err != nil || ended.Work != identityapi.WorkStop {
			return err
		}
		if stands, err := members.Ended(ctx, sess, ended); err != nil || !stands {
			return err
		}
		if ended.WorkspaceID != sess.Workspace().ID() {
			return fmt.Errorf("%s %s names workspace %s, queued in %s", e.EventType, e.EventID, ended.WorkspaceID, sess.Workspace().ID())
		}
		n, err := m.s.CancelRunsOf(ctx, sess, ended.UserID, ended.OccurredAt)
		if n > 0 && m.d.Service.Log != nil {
			m.d.Service.Log.InfoContext(ctx, "Runs cancelled: the member who started them was removed", "user_id", ended.UserID, "runs", n)
		}
		return err
	}
}

// WorkspaceArchivedHandler acts on an archiving from the outbox (workspace.archived): every run of
// the workspace that has not finished is cancelled, unless the workspace was restored since.
func (m *Surface) WorkspaceArchivedHandler(archive identityapi.WorkspaceArchive) events.OutboxHandler {
	return func(ctx context.Context, sess db.Session, e events.Envelope) error {
		ws, err := identityapi.ArchivedWorkspaceOf(e)
		if err != nil {
			return err
		}
		if ws != sess.Workspace().ID() {
			return fmt.Errorf("%s %s names workspace %s, queued in %s", e.EventType, e.EventID, ws, sess.Workspace().ID())
		}
		if archived, err := archive.Archived(ctx, sess.Q(), ws); err != nil || !archived {
			return err
		}
		n, err := m.s.CancelRunsIn(ctx, sess)
		if n > 0 && m.d.Service.Log != nil {
			m.d.Service.Log.InfoContext(ctx, "Runs cancelled: their workspace was archived", "workspace_id", ws, "runs", n)
		}
		return err
	}
}

// HeldCalls passes calls outside a run that the policy holds through their approval.
func (m *Surface) HeldCalls() api.HeldCalls { return m.s }

// TaskFileURLs signs downloads of the files a runner's turn works on.
func (m *Surface) TaskFileURLs() api.TaskFileURLs { return m.s }
