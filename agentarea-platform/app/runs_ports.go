package app

import (
	"context"
	"errors"
	"fmt"
	"path"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/money"
	kscope "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	agentsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/api"
	agentsservice "github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/service"
	connectionsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
	projectsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/projects/api"
	runsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	runsservice "github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/service"
	sandboxapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
	streamsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/domain"
	streamsservice "github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/service"
)

// mcpCaller runs a run's MCP tool calls through connections (connections
// PORTING-NOTES "Runs adapter"); a failed call is a result, not an error.
type mcpCaller struct{ t connectionsapi.MCPTools }

func (c mcpCaller) Call(ctx context.Context, inv runsservice.ToolInvocation) (runsservice.ToolOutput, error) {
	b := inv.Binding.MCP
	if b == nil {
		return runsservice.ToolOutput{}, fmt.Errorf("tool %s is bound to mcp without an instance", inv.ToolName)
	}
	call := connectionsapi.MCPCall{
		WorkspaceID: inv.Principal.WorkspaceID, UserID: inv.Principal.UserID, AgentID: inv.Principal.AgentID,
		TaskID: inv.TaskID, ToolCallID: inv.ToolCallID, InstanceID: b.InstanceID, Tool: b.RawName,
		Args: inv.Args, TaskMetadata: inv.RunMetadata, Paid: paidCall(inv),
	}
	if call.Tool == "" {
		call.Tool = inv.ToolName
	}
	if inv.Progress != nil {
		call.Progress = func(progress float64, total *float64, message string) {
			inv.Progress(runsservice.ToolProgress{Progress: progress, Total: total, Message: message})
		}
	}
	r, err := c.t.Call(ctx, call)
	if u, ok := errors.AsType[*connectionsapi.ServerUnreachableError](err); ok {
		return runsservice.ToolOutput{}, &runsservice.UnreachableError{Service: "MCP server '" + u.Server + "'", NoCapacity: u.NoCapacity, Err: u.Err}
	}
	if err != nil {
		return runsservice.ToolOutput{}, err
	}
	out := runsservice.ToolOutput{
		Success: r.Success, Result: r.Result, Error: r.Error, Source: "mcp",
		ServerInstanceID: r.ServerInstanceID, ServerName: b.ServerName, ServerIcon: b.ServerIcon, MCPAppTool: b.OpensApp,
		StructuredContent: r.StructuredContent, StructuredContentDropped: r.StructuredContentDropped, MeteredMeta: r.Meta,
	}
	out.Payments, out.ServiceCost = toolPayments(r.Payments)
	for _, f := range r.Files {
		out.Files = append(out.Files, runsservice.ToolFile{Name: f.Name, MimeType: f.MimeType, Data: f.Data, Open: f.Open})
	}
	return out, nil
}

// ReleaseTask stops the MCP servers that ran for one task alone.
func (c mcpCaller) ReleaseTask(ctx context.Context, workspaceID, taskID string) error {
	return c.t.ReleaseTask(ctx, workspaceID, taskID)
}

// openAPICaller runs a run's OpenAPI operation calls through connections.
type openAPICaller struct{ t connectionsapi.OpenAPITools }

func (c openAPICaller) Call(ctx context.Context, inv runsservice.ToolInvocation) (runsservice.ToolOutput, error) {
	b := inv.Binding.OpenAPI
	if b == nil {
		return runsservice.ToolOutput{}, fmt.Errorf("tool %s is bound to openapi without a connection", inv.ToolName)
	}
	ws, err := kscope.NewWorkspace(inv.Principal.WorkspaceID, "")
	if err != nil {
		return runsservice.ToolOutput{}, err
	}
	op := b.OperationID
	if op == "" {
		op = inv.ToolName
	}
	endUser, _ := inv.RunMetadata[runsapi.MetaEndUserID].(string)
	r := c.t.CallOpenAPI(ctx, ws, connectionsapi.OpenAPICall{EndUserID: endUser, Accounts: accountsOf(inv.RunMetadata),
		UserID: inv.Principal.UserID, AgentID: inv.Principal.AgentID, ConnectionID: b.ConnectionID,
		Operation: op, Args: inv.Args, ToolCallID: inv.ToolCallID, Paid: paidCall(inv), OpenFile: callFile(inv), Retried: inv.Retried})
	out := runsservice.ToolOutput{Success: r.Success, Result: r.Result, Error: r.Error, Source: "openapi", MeteredBody: r.Body,
		ServerName: b.ConnectionName, ServerIcon: b.ConnectionIcon}
	out.Payments, out.ServiceCost = toolPayments(r.Payments)
	return out, nil
}

// accountsOf are the end user's accounts a task names; metadata went through JSON.
func accountsOf(meta map[string]any) []string {
	switch l := meta[runsapi.MetaConnectionAccounts].(type) {
	case []string:
		return l
	case []any:
		out := make([]string, 0, len(l))
		for _, v := range l {
			if s, ok := v.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// callFile opens the task's files a call sends.
func callFile(inv runsservice.ToolInvocation) connectionsapi.OpenCallFile {
	return func(ctx context.Context, p string) (connectionsapi.CallFile, error) {
		f, err := inv.OpenFile(ctx, p)
		if refused, ok := errors.AsType[*runsservice.FileRefused](err); ok {
			return connectionsapi.CallFile{}, &connectionsapi.CallFileRefused{Msg: refused.Msg}
		}
		if err != nil {
			return connectionsapi.CallFile{}, err
		}
		return connectionsapi.CallFile{Name: path.Base(p), ContentType: f.ContentType, Size: f.Size, Body: f.Body}, nil
	}
}

// paidCall keys the call's wallet payments; the budget period is the
// execution, else the task (get_payment_context).
func paidCall(inv runsservice.ToolInvocation) connectionsapi.PaidCall {
	exec := inv.ExecutionID
	if exec == "" {
		exec = inv.TaskID
	}
	return connectionsapi.PaidCall{ExecutionID: exec, CallRef: inv.CallRef}
}

// toolPayments are the call's wallet payments for the meter, and what the
// settled ones cost.
func toolPayments(ps []connectionsapi.Payment) ([]runsservice.Payment, money.Decimal) {
	var out []runsservice.Payment
	cost := money.Zero()
	for _, p := range ps {
		out = append(out, runsservice.Payment{Protocol: p.Protocol, Amount: p.Amount, Currency: "USD", Network: p.Network,
			Recipient: p.Recipient, TxHash: p.TxHash, IdempotencyKey: p.IdempotencyKey, Settled: p.Settled, AlreadySettled: p.AlreadySettled})
		if p.Settled {
			cost = cost.Add(p.Amount)
		}
	}
	return out, cost
}

// notFound maps streams' gone trigger to the runs port's ErrNotFound.
func notFound(err error) error {
	if errors.Is(err, domain.ErrNotFound) {
		return fmt.Errorf("%w: %w", runsservice.ErrNotFound, err)
	}
	return err
}

// streamsTriggers is runs' service.Triggers over streams' scheduling side.
type streamsTriggers struct{ s *streamsservice.Scheduling }

func cronTrigger(r streamsapi.CronRow) runsservice.CronTrigger {
	return runsservice.CronTrigger{ID: r.ID, CronExpression: r.CronExpression, TimeZone: r.TimeZone, Active: r.Active}
}

func (t streamsTriggers) CronTriggers(ctx context.Context) ([]runsservice.CronTrigger, error) {
	rows, err := t.s.CronTriggers(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]runsservice.CronTrigger, len(rows))
	for i, r := range rows {
		out[i] = cronTrigger(r)
	}
	return out, nil
}

func (t streamsTriggers) CronTrigger(ctx context.Context, id string) (runsservice.CronTrigger, bool, error) {
	r, ok, err := t.s.CronTrigger(ctx, id)
	return cronTrigger(r), ok, err
}

func (t streamsTriggers) Trigger(ctx context.Context, id string) (runsservice.TriggerState, error) {
	s, err := t.s.Trigger(ctx, id)
	if err != nil {
		return runsservice.TriggerState{}, notFound(err)
	}
	return runsservice.TriggerState{ID: s.ID, Name: s.Name, WorkspaceID: s.WorkspaceID, Active: s.Active}, nil
}

func (t streamsTriggers) EvaluateConditions(ctx context.Context, id string, eventData map[string]any) (bool, error) {
	return t.s.EvaluateConditions(ctx, id, eventData)
}

func (t streamsTriggers) Fire(ctx context.Context, f runsservice.TriggerFire) (runsservice.TriggerFiring, error) {
	r, err := t.s.Fire(ctx, streamsapi.TriggerFire{TriggerID: f.TriggerID, Data: f.Data, TaskID: f.TaskID,
		OriginType: f.Provenance.OriginType, OriginID: f.Provenance.OriginID, CorrelationID: f.Provenance.CorrelationID})
	if err != nil {
		return runsservice.TriggerFiring{}, notFound(err)
	}
	return runsservice.TriggerFiring{Outcome: r.Outcome, Reason: r.Reason, TaskID: r.TaskID, ExecutionID: r.ExecutionID,
		BlockedBy: r.BlockedBy, Verdict: r.Verdict}, nil
}

func (t streamsTriggers) RecordExecution(ctx context.Context, id string, r runsservice.TriggerExecutionRecord) (runsservice.RecordedTriggerExecution, error) {
	got, err := t.s.RecordExecution(ctx, id, streamsapi.ExecutionRecord{Status: r.Status, ExecutionTime: r.ExecutionTime,
		TaskID: r.TaskID, ErrorMessage: r.ErrorMessage, TriggerData: r.TriggerData})
	if err != nil {
		return runsservice.RecordedTriggerExecution{}, notFound(err)
	}
	return runsservice.RecordedTriggerExecution{ID: got.ID, ExecutedAt: got.ExecutedAt}, nil
}

// streamsBatches is runs' service.TriggerBatches over streams.
type streamsBatches struct{ s *streamsservice.Scheduling }

func triggerBatch(b runsservice.TriggerBatch) streamsapi.TriggerBatch {
	return streamsapi.TriggerBatch{TriggerID: b.TriggerID, SubscriptionID: b.SubscriptionID, WorkspaceID: b.WorkspaceID,
		ConfiguredBy: b.ConfiguredBy, Caller: b.Caller, WorkflowID: b.WorkflowID, EventIDs: b.EventIDs, Reason: b.Reason}
}

func (t streamsBatches) Fire(ctx context.Context, b runsservice.TriggerBatch) (int, error) {
	return t.s.FireBatch(ctx, triggerBatch(b))
}

func (t streamsBatches) Close(ctx context.Context, b runsservice.TriggerBatch) (int, error) {
	return t.s.CloseBatch(ctx, triggerBatch(b))
}

// runTools is RunDefinitions.Tools over connections' run tool resolution.
type runTools struct{ t connectionsapi.RunTools }

func (r runTools) Tools(ctx context.Context, p runsservice.Principal, req runsservice.ToolsRequest) (runsservice.ToolSet, error) {
	ts, err := r.t.RunTools(ctx, connectionsapi.RunToolsRequest{WorkspaceID: p.WorkspaceID, UserID: p.UserID, AgentID: p.AgentID,
		TaskID: req.TaskID, Agent: req.Agent, ConnectionIDs: req.ConnectionIDs, ConnectionTools: req.ConnectionTools})
	switch {
	case errors.Is(err, connectionsapi.ErrToolsNotFound):
		err = errors.Join(runsservice.ErrNotFound, err)
	case errors.Is(err, connectionsapi.ErrToolsRefused):
		err = errors.Join(runsservice.ErrRefused, err)
	}
	return runsservice.ToolSet(ts), err
}

// runSkills, runInstructions and runInputs are the other reads of
// RunDefinitions, answered by agents, projects and sandbox.
type (
	runSkills interface {
		Skills(ctx context.Context, p runsservice.Principal, agent runsapi.AgentSpec, skillIDs []string) ([]runsapi.Skill, []runsapi.WithheldSkill, error)
	}
	runInstructions interface {
		ProjectInstructions(ctx context.Context, p runsservice.Principal, projectID string) ([]string, error)
	}
	runInputs interface {
		Inputs(ctx context.Context, p runsservice.Principal, req runsservice.InputsRequest) ([]runsapi.InputFile, error)
	}
)

// runDefinitions is runs' RunDefinitions over its owners.
type runDefinitions struct {
	savedTasks
	runTools
	runSkills
	runInstructions
	runInputs
}

// newRunDefinitions is nil until every owner answers its part, so the worker
// names the port missing instead of failing a run.
func newRunDefinitions(saved savedTasks, tools runTools, skills runSkills, instructions runInstructions, inputs runInputs) runsservice.RunDefinitions {
	if saved.s == nil || tools.t == nil || skills == nil || instructions == nil || inputs == nil {
		return nil
	}
	return runDefinitions{saved, tools, skills, instructions, inputs}
}

// savedTasks is RunDefinitions.SavedTask over agents.
type savedTasks struct{ s agentsapi.Standing }

func (t savedTasks) SavedTask(ctx context.Context, p runsservice.Principal, id string) (runsapi.SavedTask, error) {
	ws, err := runsWorkspace(p)
	if err != nil {
		return runsapi.SavedTask{}, err
	}
	d, ok, err := t.s.TaskDefinition(ctx, ws, id)
	if invalid, isInvalid := errors.AsType[*agentsservice.TaskDefInvalidError](err); isInvalid {
		return runsapi.SavedTask{}, errors.Join(runsservice.ErrRefused, invalid)
	}
	if err != nil {
		return runsapi.SavedTask{}, err
	}
	if !ok {
		return runsapi.SavedTask{}, fmt.Errorf("saved task %s: %w", id, runsservice.ErrNotFound)
	}
	work, err := runSteps([]agentsapi.ResolvedTaskStep{{Name: d.Name, Description: d.Description, AgentID: d.AgentID,
		Parameters: d.Parameters, Acceptance: d.Acceptance, TaskStep: agentsapi.TaskStep{TaskDefinitionID: d.ID}}})
	if err != nil {
		return runsapi.SavedTask{}, err
	}
	steps, err := runSteps(d.Resolved)
	return runsapi.SavedTask{Work: work[0], Steps: steps}, err
}

func runsWorkspace(p runsservice.Principal) (kscope.Workspace, error) {
	return kscope.NewWorkspace(p.WorkspaceID, "")
}

func runsSkillErr(err error) error {
	var u *agentsapi.SkillUnreachableError
	switch {
	case errors.Is(err, agentsapi.ErrSkillNotFound), errors.Is(err, agentsapi.ErrNotFound):
		return errors.Join(runsservice.ErrNotFound, err)
	case errors.Is(err, agentsapi.ErrSkillRefused):
		return errors.Join(runsservice.ErrRefused, err)
	case errors.As(err, &u):
		return &runsservice.UnreachableError{Service: u.Service, Err: u.Err}
	}
	return err
}

// runSkillsPort is RunDefinitions.Skills over agents.
type runSkillsPort struct{ s agentsapi.RunSkills }

func (r runSkillsPort) Skills(ctx context.Context, p runsservice.Principal, agent runsapi.AgentSpec, ids []string) ([]runsapi.Skill, []runsapi.WithheldSkill, error) {
	ws, err := runsWorkspace(p)
	if err != nil {
		return nil, nil, err
	}
	s, w, err := r.s.Offered(ctx, ws, agent.ID, ids)
	return s, w, runsSkillErr(err)
}

// skillPackages is runs' SkillPackages over agents.
type skillPackages struct{ s agentsapi.RunSkills }

func (k skillPackages) Allow(ctx context.Context, p runsservice.Principal, sk runsapi.Skill) error {
	ws, err := runsWorkspace(p)
	if err != nil {
		return err
	}
	return runsSkillErr(k.s.Allow(ctx, ws, sk))
}

func (k skillPackages) ReadSkillMD(ctx context.Context, p runsservice.Principal, sk runsapi.Skill) (string, error) {
	ws, err := runsWorkspace(p)
	if err != nil {
		return "", err
	}
	body, err := k.s.ReadSkillMD(ctx, ws, sk)
	return body, runsSkillErr(err)
}

func (k skillPackages) Package(ctx context.Context, p runsservice.Principal, sk runsapi.Skill) (sandboxapi.SkillPackage, error) {
	ws, err := runsWorkspace(p)
	if err != nil {
		return sandboxapi.SkillPackage{}, err
	}
	pkg, err := k.s.Package(ctx, ws, sk)
	if err != nil {
		return sandboxapi.SkillPackage{}, runsSkillErr(err)
	}
	out := sandboxapi.SkillPackage{Prefix: pkg.Prefix, Files: make([]sandboxapi.PackageFile, len(pkg.Files))}
	for i, f := range pkg.Files {
		out.Files[i] = sandboxapi.PackageFile(f)
	}
	return out, nil
}

// runInstructionsPort is RunDefinitions.ProjectInstructions over projects.
type runInstructionsPort struct{ p projectsapi.RunInstructions }

func (r runInstructionsPort) ProjectInstructions(ctx context.Context, p runsservice.Principal, projectID string) ([]string, error) {
	ws, err := runsWorkspace(p)
	if err != nil {
		return nil, err
	}
	out, err := r.p.Blocks(ctx, ws, p.AgentID, projectID)
	if errors.Is(err, projectsapi.ErrInvalidProject) {
		err = errors.Join(runsservice.ErrNotFound, err)
	}
	return out, err
}

// runInputsPort is RunDefinitions.Inputs over sandbox.
type runInputsPort struct{ i sandboxapi.RunInputs }

func (r runInputsPort) Inputs(ctx context.Context, p runsservice.Principal, req runsservice.InputsRequest) ([]runsapi.InputFile, error) {
	ws, err := runsWorkspace(p)
	if err != nil {
		return nil, err
	}
	in, err := r.i.Prepare(ctx, ws, sandboxapi.RunInputsRequest{TaskID: req.TaskID, UserID: p.UserID, Paths: req.FileIDs,
		TriggerEvent: req.TriggerEvent, TriggerEventFileName: req.TriggerEventFileName})
	if errors.Is(err, sandboxapi.ErrInputRefused) {
		return nil, errors.Join(runsservice.ErrRefused, err)
	}
	if err != nil {
		return nil, err
	}
	out := make([]runsapi.InputFile, len(in))
	for i, f := range in {
		out[i] = runsapi.InputFile{Path: f.Path, Kind: f.Kind, SHA256: f.SHA256, Size: f.Size}
	}
	return out, nil
}

// processorRunner is streams' ProcessorRunner over the sandbox.
type processorRunner struct{ p sandboxapi.Processors }

func (r processorRunner) Run(ctx context.Context, ws, session, command string, timeout time.Duration, max int) (streamsservice.CodeRun, error) {
	run, err := r.p.Run(ctx, ws, session, command, timeout, max)
	if err != nil {
		return streamsservice.CodeRun{}, errors.Join(streamsservice.ErrProcessorRuntimeUnavailable, err)
	}
	return streamsservice.CodeRun(run), nil
}
