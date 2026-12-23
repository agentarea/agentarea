package workflows

import (
	"slices"
	"strings"
	"time"

	"go.temporal.io/sdk/workflow"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/money"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
)

// agentRun is the state of one AgentExecutionWorkflow execution. The workflow
// history is the loop state; the conversation lives in the task log.
type agentRun struct {
	ids   *ids
	queue string
	// filesMu lets one child at a time deliver its files into the run's.
	filesMu workflow.Mutex

	executionID string
	principal   Principal
	taskID      string
	goal        *Goal
	cfg         api.RunConfig
	configured  bool
	tools       []api.ToolDefinition
	metadata    map[string]any
	interaction domain.InteractionCapabilities
	// modelOverride is the model a change_model command chose; a turn's reloaded config keeps it.
	modelOverride string

	status           string
	iteration        int
	toolCallsUsed    int
	releasedCalls    int // toolCallsUsed when the run's own MCP servers were last released
	tokensUsed       int64
	lastPromptTokens int64
	messages         []Message
	nextSeq          int64
	seenURLs         []string
	truncatedReply   string
	// emptyReplies counts the model's replies in a row with no answer and no tool call.
	emptyReplies       int
	success            bool
	finalResponse      string
	failureReason      string
	errorMessage       string
	blockedReason      string
	validationState    string
	validationRepairs  int
	validationTerminal bool
	// acceptanceRepairs is how many rejected results went back to the model; acceptanceChecks names each check's subtask.
	acceptanceRepairs int
	acceptanceChecks  int
	acceptanceOver    bool
	acceptanceNotes   []string
	// acceptanceAsked is what a customer wrote that the result answers; empty for the task itself.
	acceptanceAsked string
	// steps is how far the task's steps got; nil for a task without steps.
	steps *domain.StepsState

	budgetLimit       money.Decimal
	cost              money.Decimal
	currency          string
	budgetWarningSent bool
	delegatedCost     money.Decimal
	serviceCostUsed   money.Decimal
	llmCostUsed       money.Decimal
	assignment        Assignment
	loop              Loop
	// turnResults holds the results of the calls of the turn being run, by call id.
	turnResults map[string]string

	contextWindow      int
	contextUsage       int64
	contextWarningSent bool
	compactionCount    int
	historyChunks      int
	activatedSkills    []string
	skillTokensUsed    int
	runStartedAt       *time.Time
	chainExpiresAt     *time.Time
	continuedFromRunID string

	paused               bool
	pauseReason          string
	awaitingInput        bool
	escalations          map[string]*Escalation
	escalationOrder      []string
	inputRequests        map[string]*InputRequest
	inputOrder           []string
	messageQueue         []QueuedMessage
	a2uiQueue            []map[string]any
	a2uiSurfaces         map[string]map[string]string
	completionPublished  bool
	waitingContinuation  bool
	continuationInFlight bool
	continuationReason   string
	continuationMessage  string
	continuationCount    int
	policyFixedLimit     string
	monthlyCapMessage    string
	reportedLLMFailure   error
	completedStatus      *TaskStatus

	agentSpendBaseline   *money.Decimal
	agentSpendMark       money.Decimal
	agentCapCountsSvc    bool
	agentCapCurrency     string
	agentCapReadCurrent  bool
	currentAgentCap      *money.Decimal
	resumePromptMissing  bool
	conversationSeeded   bool
	turnCallIDs          []string
	recordedTurnCalls    []ToolCall
	recordedTurnAnswered []string
	stoppedToolCalls     []ToolCall
	stoppedModelCall     bool
	compactionFloor      *int64
	awaitingFloor        bool

	waitingForOutage  bool
	outageReason      string
	outageServiceName string
	outageSince       time.Time
	outageWaiters     int
	retryOutageAsked  int
	wakeWait          bool

	runner runnerState

	pending []Event
}

func newAgentRun() *agentRun {
	return &agentRun{
		status:          StatusInitializing,
		validationState: "pending",
		escalations:     map[string]*Escalation{},
		inputRequests:   map[string]*InputRequest{},
		a2uiSurfaces:    map[string]map[string]string{},
		interaction:     domain.DefaultInteraction(),
		metadata:        map[string]any{},
	}
}

// emit adds an event to the pending events (EventManager.add_event): payload
// first, the run's identity last, sanitized where the type needs it.
func (r *agentRun) emit(ctx workflow.Context, eventType string, data map[string]any) {
	if !domain.KnownEventType(eventType) {
		panic("runs: unknown event type " + eventType)
	}
	out := make(map[string]any, len(data)+4)
	for k, v := range data {
		out[k] = v
	}
	out["task_id"] = r.taskID
	out["agent_id"] = r.principal.AgentID
	out["execution_id"] = r.executionID
	if r.principal.WorkspaceID != "" {
		out["workspace_id"] = r.principal.WorkspaceID
	}
	out = domain.EnsureTerminalMessage(eventType, out)
	r.pending = append(r.pending, Event{ID: r.ids.uuid(), Type: eventType, Data: out, Timestamp: workflow.Now(ctx).UTC()})
}

// record writes the pending rows, the task status and the events in one
// record activity; every row carries an id the workflow assigned.
func (r *agentRun) record(ctx workflow.Context, status *TaskStatus) error {
	_, err := r.recordTurn(ctx, status, false)
	return err
}

// recordTurn is record that also marks the start of a follow-up turn; it answers whether the
// recorded result confirmed the mark.
func (r *agentRun) recordTurn(ctx workflow.Context, status *TaskStatus, turnStart bool) (bool, error) {
	events := r.pending
	messages := r.messages
	if len(events) == 0 && len(messages) == 0 && status == nil {
		return false, nil
	}
	r.pending = nil
	iteration := r.iteration
	rows := make([]LogRow, 0, len(messages)+len(events))
	for i, m := range messages {
		rows = append(rows, LogRow{
			Seq: r.nextSeq + int64(i), EventID: r.ids.uuid(), Kind: kindOf(m), Role: m.Role, Content: m.Content,
			ToolCalls: m.ToolCalls, ToolCallID: m.ToolCallID, Name: m.Name, Attachments: m.Attachments,
			Meta: m.Meta, Iteration: ptr(iteration),
		})
	}
	var live []Event
	for _, e := range events {
		if domain.LiveOnly(e.Type) {
			live = append(live, e)
			continue
		}
		ts := e.Timestamp
		rows = append(rows, LogRow{
			Seq: r.nextSeq + int64(len(rows)), EventID: e.ID, Kind: "event", Role: "event", Name: e.Type,
			Meta: e.Data, Iteration: ptr(iteration), Timestamp: &ts,
		})
	}
	req := RecordRequest{Principal: r.principal, TaskID: r.taskID, ExecutionID: r.executionID, Rows: rows, Live: live, Status: status, TurnStart: turnStart}
	var res RecordResult
	if err := workflow.ExecuteActivity(activityCtx(ctx, api.ActivityRecord, "", 0), api.ActivityRecord, req).Get(ctx, &res); err != nil {
		return false, err
	}
	r.rememberExternalURLs(messages)
	r.noteToolResults(messages)
	r.messages = slices.Clone(r.messages[len(messages):])
	r.nextSeq += int64(len(rows))
	if len(messages) > 0 && workflow.GetVersion(ctx, versionRecordedMessagesCount, workflow.DefaultVersion, 1) == 1 {
		r.lastPromptTokens += recordedTokens(messages)
	}
	for _, m := range messages {
		switch {
		case m.Role == "assistant":
			r.recordedTurnCalls = slices.Clone(m.ToolCalls)
			r.recordedTurnAnswered = nil
		case m.Role == "tool" && m.ToolCallID != "":
			r.recordedTurnAnswered = append(r.recordedTurnAnswered, m.ToolCallID)
		}
	}
	return res.TurnStart, nil
}

func kindOf(m Message) string {
	if m.Kind == "" {
		return "message"
	}
	return m.Kind
}

func (r *agentRun) publish(ctx workflow.Context) error { return r.record(ctx, nil) }

func (r *agentRun) persistStatus(ctx workflow.Context, st TaskStatus) error {
	st.RunStartedAt, st.Steps = r.runStartedAt, r.steps
	return r.record(ctx, &st)
}

func (r *agentRun) statusOnly(status string) TaskStatus { return TaskStatus{Status: status} }

func (r *agentRun) rememberExternalURLs(messages []Message) {
	var entries []domain.Entry
	for _, m := range messages {
		entries = append(entries, domain.Entry{Role: m.Role, Content: m.Content})
	}
	for _, u := range domain.ExternalURLs(entries) {
		if !slices.Contains(r.seenURLs, u) {
			r.seenURLs = append(r.seenURLs, u)
		}
	}
	if len(r.seenURLs) > seenURLsLimit {
		r.seenURLs = r.seenURLs[len(r.seenURLs)-seenURLsLimit:]
	}
}

func (r *agentRun) counters() Counters {
	return Counters{Cost: r.cost, Tokens: r.tokensUsed, ServiceCost: r.serviceCostUsed}
}

func (r *agentRun) ownCost() money.Decimal {
	return maxDec(r.cost.Sub(r.delegatedCost), money.Zero())
}

func (r *agentRun) remaining() money.Decimal {
	return maxDec(r.budgetLimit.Sub(r.spent()), money.Zero())
}

func (r *agentRun) describe(d money.Decimal) string {
	if r.currency != "" {
		return d.String() + " " + r.currency
	}
	return d.String()
}

// sharedFilesTask is the task whose files a subtask works on (its parent's); "" for a run on its own.
func (r *agentRun) sharedFilesTask() string {
	t, _ := r.metadata[workspaceTaskKey].(string)
	return t
}

// filesTask is the task whose sandbox and files the run works on.
func (r *agentRun) filesTask() string {
	return firstNonEmpty(r.sharedFilesTask(), r.taskID)
}

func (r *agentRun) isDelegationChild() bool { return r.metadata["source"] == "agent_delegation" }

func (r *agentRun) questionsAvailable() bool {
	return domain.QuestionsAvailable(r.cfg.Policy, r.interaction.AllowQuestions)
}

func (r *agentRun) a2uiAvailable() bool { return r.cfg.Agent.A2UIEnabled && r.interaction.AllowA2UI }

func (r *agentRun) followUpWindow() (time.Duration, bool) {
	var params map[string]any
	if r.goal != nil {
		params = r.goal.Context
	}
	return domain.FollowUpWindow(params, r.interaction)
}

func (r *agentRun) callInHistory(id string) bool {
	if slices.Contains(r.turnCallIDs, id) {
		return true
	}
	for _, m := range r.messages {
		for _, c := range m.ToolCalls {
			if c.ID == id {
				return true
			}
		}
	}
	return false
}

// lastTurnToolCalls are the latest model turn's calls and the ids a result answers.
func (r *agentRun) lastTurnToolCalls() ([]ToolCall, []string) {
	last := -1
	for i := len(r.messages) - 1; i >= 0; i-- {
		if r.messages[i].Role == "assistant" {
			last = i
			break
		}
	}
	var calls []ToolCall
	var answered []string
	after := r.messages
	if last >= 0 {
		calls = slices.Clone(r.messages[last].ToolCalls)
		after = r.messages[last+1:]
	} else {
		calls = slices.Clone(r.recordedTurnCalls)
		answered = slices.Clone(r.recordedTurnAnswered)
	}
	for _, m := range after {
		if m.Role == "tool" && m.ToolCallID != "" {
			answered = append(answered, m.ToolCallID)
		}
	}
	return calls, answered
}

func (r *agentRun) answerUnansweredToolCalls(content string) {
	calls, answered := r.lastTurnToolCalls()
	for _, c := range calls {
		if c.ID != "" && !slices.Contains(answered, c.ID) {
			r.messages = append(r.messages, Message{Role: "tool", Content: content, ToolCallID: c.ID, Name: c.Name})
			answered = append(answered, c.ID)
		}
	}
}

func (r *agentRun) answerStoppedToolCalls() {
	calls, _ := r.lastTurnToolCalls()
	for _, c := range calls {
		if slices.ContainsFunc(r.stoppedToolCalls, func(s ToolCall) bool { return s.ID == c.ID }) {
			r.messages = append(r.messages, Message{Role: "tool", Content: stoppedWhileRunning, ToolCallID: c.ID, Name: c.Name})
		}
	}
	r.answerUnansweredToolCalls(stoppedBeforeRunning)
}

func (r *agentRun) keepQueuedMessages() {
	if len(r.messageQueue) == 0 {
		return
	}
	if !r.conversationSeeded && r.goal != nil {
		r.messages = append(r.messages, r.task().message())
	}
	for _, q := range r.messageQueue {
		r.messages = append(r.messages, q.message())
	}
	r.messageQueue = nil
}

func (r *agentRun) resumable() bool { return r.conversationSeeded && !r.resumePromptMissing }

func (r *agentRun) resumeSnapshot(pending int) *ResumeSnapshot {
	return &ResumeSnapshot{
		NextSeq: r.nextSeq + int64(pending), CurrentIteration: max(r.iteration, 1),
		ToolCallsUsed: r.toolCallsUsed, TokensUsed: r.tokensUsed, LastPromptTokens: r.lastPromptTokens,
	}
}

// toolCallsValue is a turn's tool calls as the Python events carry them.
// task is the run's first message: what was asked and the context told with it.
func (r *agentRun) task() QueuedMessage {
	q := QueuedMessage{Content: r.goal.Description}
	q.Context, _ = r.goal.Context[api.ParamMessageContext].(string)
	return q
}

// followedInChat is whether people watch the run's progress in the chat it answers.
func (r *agentRun) followedInChat() bool {
	if r.goal == nil {
		return false
	}
	address, _ := r.goal.Context[api.ParamDeliveryAddress].(map[string]any)
	return address["presentation"] == "concise"
}

// narrates is whether the chat shows what the agent says beside its tool calls. A run whose answer
// is checked before anyone reads it says nothing on the way: what it writes then may quote the
// check's notes, and no check has read it.
func (r *agentRun) narrates() bool {
	_, checked := r.acceptanceSet()
	return r.followedInChat() && !checked && r.answerCheck() == nil
}

// saidWith is what the agent wrote beside calls that do work, for the chat that follows the run.
func (r *agentRun) saidWith(text string, calls []ToolCall) string {
	works := slices.ContainsFunc(calls, func(c ToolCall) bool { return c.Name != domain.ToolCompletion && c.Name != domain.ToolTaskComplete })
	if !works || !r.narrates() {
		return ""
	}
	return strings.TrimSpace(text)
}

// toolTitle is what a person calls the tool, "" when its server names none.
func (r *agentRun) toolTitle(name string) string {
	for _, t := range r.cfg.Tools {
		if t.Name == name {
			return t.Title
		}
	}
	for _, s := range r.cfg.OnDemand {
		for _, t := range s.Tools {
			if t.Name == name {
				return t.Title
			}
		}
	}
	return ""
}

// toolCallEvent is the data of a tool.call event.
func (r *agentRun) toolCallEvent(c ToolCall, args any) map[string]any {
	data := map[string]any{"tool_name": c.Name, "tool_call_id": c.ID, "iteration": r.iteration, "arguments": args}
	if title := r.toolTitle(c.Name); title != "" {
		data["title"] = title
	}
	return data
}

func toolCallsValue(calls []ToolCall) []any {
	out := make([]any, 0, len(calls))
	for _, c := range calls {
		out = append(out, map[string]any{
			"id": c.ID, "type": "function",
			"function": map[string]any{"name": c.Name, "arguments": c.Arguments},
		})
	}
	return out
}

func (r *agentRun) offered(name string) bool {
	for _, t := range r.tools {
		if t.Name == name {
			return true
		}
	}
	_, held := domain.OnDemandTool(&r.cfg, name)
	return held
}

// versionRecordedMessagesCount: messages recorded since the last model call count toward
// the context window; before it, only the messages still pending did, so a turn's tool
// results reached the model before a compaction could make room for them.
const versionRecordedMessagesCount = "recorded-messages-count-toward-the-window"

// recordedTokens are what recorded messages add to the next prompt. A compaction row and
// the messages before it are left out: it summarized them and already set the prompt to
// its own size.
func recordedTokens(messages []Message) int64 {
	var kept []Message
	for _, m := range messages {
		if m.Kind == "compaction" {
			kept = nil
			continue
		}
		kept = append(kept, m)
	}
	return estimateMessages(kept)
}
