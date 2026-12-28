package service_test

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/durable"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	identityapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/service"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/store/storetest"
)

// cancelled records the batch workflows a park cancels.
type cancelled struct {
	durable.Executor
	mu  sync.Mutex
	ids []string
}

func (c *cancelled) Cancel(_ context.Context, id string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ids = append(c.ids, id)
	return nil
}

// removalRig is a workspace whose member u1 set up triggers on an agent; the test says who
// still belongs to it.
type removalRig struct {
	ctx     context.Context
	ws      scope.Workspace
	db      storetest.DB
	svc     *service.Service
	graph   *storetest.Graph
	members storetest.Members
	sched   *storetest.Schedules
	tasks   *storetest.Tasks
	batches *cancelled
	audit   *fakeAudit
	agent   string
}

func newRemovalRig(t *testing.T) *removalRig {
	t.Helper()
	pool := storetest.Pool(t)
	ws := storetest.Workspace(t, pool)
	ctx, _ := storetest.Caller(context.Background(), ws, "u1")
	g := &removalRig{ctx: ctx, ws: ws, db: storetest.DB{Pool: pool}, graph: &storetest.Graph{AllowAll: true},
		members: storetest.Members{Gone: map[string]bool{}, Latest: map[string]string{}}, sched: &storetest.Schedules{}, tasks: &storetest.Tasks{},
		batches: &cancelled{}, audit: &fakeAudit{}, agent: uuid.NewString()}
	g.svc = service.New(service.Deps{Archives: storetest.Archives{},
		DB: g.db, Graph: g.graph, Agents: storetest.Agents{Known: map[string]bool{g.agent: true}},
		Schedules: g.sched, TriggerQueue: "trigger-schedules", Tasks: g.tasks, FiringTasks: &storetest.FiringTasks{},
		Members: g.members, Broker: &storetest.Broker{}, Executor: g.batches, Audit: g.audit, Settings: service.DefaultSettings(),
	})
	return g
}

func (g *removalRig) cron(t *testing.T) domain.Trigger {
	t.Helper()
	tr, err := g.svc.Create(g.ctx, cronNew(g.agent, true))
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

func (g *removalRig) stream(t *testing.T) domain.Trigger {
	t.Helper()
	st, err := g.svc.CreateStream(g.ctx, "s-"+uuid.NewString()[:6], "")
	if err != nil {
		t.Fatal(err)
	}
	tr, err := g.svc.Create(g.ctx, domain.NewTrigger{Name: "on order", AgentID: g.agent, Type: domain.TypeStream, Mode: domain.ModeEach, StreamID: &st.ID,
		Enabled: true, FailureThreshold: 5, TaskParameters: map[string]any{"text": "handle"}})
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

func (g *removalRig) fire(t *testing.T, id string) service.Firing {
	t.Helper()
	f, err := g.svc.Fire(g.ctx, g.ws, service.FireRequest{TriggerID: id})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func (g *removalRig) trigger(t *testing.T, id string) domain.Trigger {
	t.Helper()
	tr, err := g.svc.Trigger(g.ctx, g.ws, id)
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

func (g *removalRig) ended(t *testing.T, work string, at time.Time) {
	t.Helper()
	g.endedAs(t, "", work, at)
}

func (g *removalRig) endedAs(t *testing.T, eventID, work string, at time.Time) {
	t.Helper()
	if err := g.db.Write(g.ctx, g.ws, func(ctx context.Context, s db.Session) error {
		return g.svc.MembershipEndedHandler(ctx, s, identityapi.MembershipEnded{EventID: eventID, WorkspaceID: g.ws.ID(), UserID: "u1",
			Work: work, RemovedBy: "owner", OccurredAt: at})
	}); err != nil {
		t.Fatal(err)
	}
}

func (g *removalRig) held(t *testing.T, triggerID, workflowID string) string {
	t.Helper()
	id := uuid.NewString()
	if _, err := g.db.Pool.Exec(g.ctx, `INSERT INTO trigger_executions (id, trigger_id, status, execution_time_ms, trigger_data,
		workspace_id, created_by, workflow_id, event_id, verdict) VALUES ($1, $2, 'batched', 0, '{}', $3, 'u1', $4, $5, 'batched')`,
		id, triggerID, g.ws.ID(), workflowID, uuid.NewString()); err != nil {
		t.Fatal(err)
	}
	return id
}

func (g *removalRig) choose(t *testing.T, work string) {
	t.Helper()
	if err := g.db.Write(g.ctx, g.ws, func(ctx context.Context, s db.Session) error {
		return g.svc.RecordRemovalChoice(ctx, s, "u1", "owner", work)
	}); err != nil {
		t.Fatal(err)
	}
}

func (g *removalRig) source(t *testing.T, createdBy string) (streamID, sourceID string) {
	t.Helper()
	st, err := g.svc.CreateStream(g.ctx, "s-"+uuid.NewString()[:6], "")
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.NewString()
	if _, err := g.db.Pool.Exec(g.ctx, `INSERT INTO stream_sources (id, workspace_id, created_by, stream_id, kind, webhook_id)
		VALUES ($1, $2, $3, $4, 'platform', NULL)`, id, g.ws.ID(), createdBy, st.ID); err != nil {
		t.Fatal(err)
	}
	return st.ID, id
}

func (g *removalRig) scalar(t *testing.T, sql string, args ...any) string {
	t.Helper()
	var v string
	if err := g.db.Pool.QueryRow(g.ctx, sql, args...).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func (g *removalRig) stopped(t *testing.T, id string) bool {
	t.Helper()
	return g.scalar(t, `SELECT (stopped_at IS NOT NULL)::text FROM stream_sources WHERE id = $1`, id) == "true"
}

func TestATriggerWhoseCreatorLeftIsParkedNotFired(t *testing.T) {
	g := newRemovalRig(t)
	tr := g.cron(t)
	g.members.Gone["u1"] = true
	f := g.fire(t, tr.ID)
	if f.Outcome != service.OutcomeSkipped || !strings.HasPrefix(f.Reason, "needs_owner: u1, who set this trigger up") ||
		f.Execution == nil || f.Execution.Status != service.ExecSkipped || f.Execution.ErrorMessage == nil || *f.Execution.ErrorMessage != f.Reason {
		t.Fatalf("firing = %+v", f)
	}
	if n := len(g.tasks.Submitted()); n != 0 {
		t.Fatalf("%d tasks started", n)
	}
	if got := g.trigger(t, tr.ID); got.Status() != domain.StatusNeedsOwner {
		t.Fatalf("status %s", got.Status())
	}
	if s := g.sched.Items["cron-trigger-"+tr.ID]; !s.Paused {
		t.Fatalf("schedule %+v left running", s)
	}
}

// Only membership is checked when a trigger fires: a member who may no longer run the agent
// still has their trigger fire.
func TestAMemberWithoutExecuteStillHasTheirTriggerFire(t *testing.T) {
	g := newRemovalRig(t)
	tr := g.cron(t)
	g.graph.AllowAll = false
	if f := g.fire(t, tr.ID); f.Outcome != service.OutcomeReacted || len(g.tasks.Submitted()) != 1 {
		t.Fatalf("firing = %+v", f)
	}
}

func TestParkingAtFireTimeClosesOpenBatches(t *testing.T) {
	g := newRemovalRig(t)
	tr := g.stream(t)
	held := uuid.NewString()
	if _, err := g.db.Pool.Exec(g.ctx, `INSERT INTO trigger_executions (id, trigger_id, status, execution_time_ms, trigger_data,
		workspace_id, created_by, workflow_id, event_id, verdict) VALUES ($1, $2, 'batched', 0, '{}', $3, 'u1', 'batch-wf', $4, 'batched')`,
		held, tr.ID, g.ws.ID(), uuid.NewString()); err != nil {
		t.Fatal(err)
	}
	g.members.Gone["u1"] = true
	if f := g.fire(t, tr.ID); f.Outcome != service.OutcomeSkipped {
		t.Fatalf("firing = %+v", f)
	}
	if got := g.scalar(t, `SELECT verdict FROM trigger_executions WHERE id = $1`, held); got != domain.VerdictSkipped {
		t.Fatalf("held event verdict %q", got)
	}
	if !slices.Contains(g.batches.ids, "batch-wf") {
		t.Fatalf("batch workflows cancelled %v", g.batches.ids)
	}
	if got := g.scalar(t, `SELECT status FROM stream_subscriptions WHERE trigger_id = $1`, tr.ID); got != domain.SubPaused {
		t.Fatalf("subscription %q", got)
	}
}

// The batch firing the trigger settles its own events once; parking leaves it open and does not
// cancel its workflow, and closes the trigger's other batches.
func TestParkingWhileABatchFiresLeavesThatBatchToSettle(t *testing.T) {
	g := newRemovalRig(t)
	tr := g.stream(t)
	own, other := g.held(t, tr.ID, "wf-own"), g.held(t, tr.ID, "wf-other")
	g.members.Gone["u1"] = true
	f, err := g.svc.Fire(g.ctx, g.ws, service.FireRequest{TriggerID: tr.ID, BatchWorkflowID: "wf-own"})
	if err != nil || f.Outcome != service.OutcomeSkipped {
		t.Fatalf("firing = %+v %v", f, err)
	}
	if got := g.scalar(t, `SELECT verdict FROM trigger_executions WHERE id = $1`, own); got != "batched" {
		t.Fatalf("the firing batch's event was settled by the park: %q", got)
	}
	if got := g.scalar(t, `SELECT verdict FROM trigger_executions WHERE id = $1`, other); got != domain.VerdictSkipped {
		t.Fatalf("another batch's event = %q", got)
	}
	if slices.Contains(g.batches.ids, "wf-own") || !slices.Contains(g.batches.ids, "wf-other") {
		t.Fatalf("batch workflows cancelled %v", g.batches.ids)
	}
}

// A stop retried after the member came back and was removed again with keep does nothing: only
// the latest removal acts.
func TestAnOlderRemovalDoesNotOverrideTheLatest(t *testing.T) {
	g := newRemovalRig(t)
	tr := g.cron(t)
	_, src := g.source(t, "u1")
	g.members.Gone["u1"] = true
	g.members.Latest["u1"] = "e2"
	g.endedAs(t, "e2", identityapi.WorkKeep, time.Now())
	g.endedAs(t, "e1", identityapi.WorkStop, time.Now())
	got := g.trigger(t, tr.ID)
	if got.Status() != domain.StatusActive || got.KeptAt == nil || g.stopped(t, src) {
		t.Fatalf("trigger %s kept %v, source stopped %v", got.Status(), got.KeptAt, g.stopped(t, src))
	}
}

// Switching a parked trigger on through an update hands it over as /enable does.
func TestEnablingThroughAnUpdateTakesOverAsEnableDoes(t *testing.T) {
	g := newRemovalRig(t)
	tr := g.cron(t)
	g.members.Gone["u1"] = true
	g.ended(t, identityapi.WorkStop, time.Now())
	ctx, _ := storetest.Caller(context.Background(), g.ws, "u2")
	on := true
	got, err := g.svc.Update(ctx, tr.ID, service.Patch{Enabled: &on})
	if err != nil {
		t.Fatal(err)
	}
	if got.CreatedBy != "u2" || got.Status() != domain.StatusActive || got.KeptAt != nil {
		t.Fatalf("updated = %+v", got)
	}
	var took int
	for _, r := range g.audit.recs {
		if r.Action == "trigger.take_over" && r.ResourceID == tr.ID && r.Metadata["previous_owner"] == "u1" {
			took++
		}
	}
	if took != 1 {
		t.Fatalf("take-over audits %d", took)
	}
}

func TestAManualFireIsNotCheckedAgainstTheCreator(t *testing.T) {
	g := newRemovalRig(t)
	tr := g.cron(t)
	g.members.Gone["u1"] = true
	execute, _ := authz.RelationForPermission("execute")
	g.graph.AllowAll = false
	g.graph.Grant(authz.UserSubject("u2"), execute, g.agent)
	ctx, _ := storetest.Caller(context.Background(), g.ws, "u2")
	f, err := g.svc.Fire(ctx, g.ws, service.FireRequest{TriggerID: tr.ID, FiredBy: "u2", Actor: "u2"})
	if err != nil || f.Outcome != service.OutcomeReacted {
		t.Fatalf("manual fire = %+v %v", f, err)
	}
}

func TestAKeptTriggerFiresOnlyWhileItsCreatorIsGone(t *testing.T) {
	g := newRemovalRig(t)
	tr := g.cron(t)
	g.choose(t, identityapi.WorkKeep)
	g.members.Gone["u1"] = true
	f := g.fire(t, tr.ID)
	reqs := g.tasks.Submitted()
	if f.Outcome != service.OutcomeReacted || len(reqs) != 1 || reqs[0].UserID != "u1" {
		t.Fatalf("kept trigger firing = %+v requests %+v", f, reqs)
	}
	got := g.trigger(t, tr.ID)
	if got.Status() != domain.StatusActive || got.KeptBy == nil || *got.KeptBy != "owner" || got.KeptAt == nil {
		t.Fatalf("kept trigger = %+v", got)
	}
}

func TestStoppingARemovedMembersWorkParksTriggersAndStopsSources(t *testing.T) {
	g := newRemovalRig(t)
	cron, stream := g.cron(t), g.stream(t)
	_, mine := g.source(t, "u1")
	_, theirs := g.source(t, "u2")
	if triggers, sources, err := g.svc.MemberWork(g.ctx, g.ws, "u1"); err != nil || triggers != 2 || sources != 1 {
		t.Fatalf("work = %d triggers %d sources %v", triggers, sources, err)
	}
	g.choose(t, identityapi.WorkKeep)
	g.choose(t, identityapi.WorkStop)
	g.members.Gone["u1"] = true
	removed := time.Now()
	later := g.cron(t)
	g.ended(t, identityapi.WorkStop, removed)
	for _, id := range []string{cron.ID, stream.ID} {
		got := g.trigger(t, id)
		if got.Status() != domain.StatusNeedsOwner || got.KeptAt != nil {
			t.Fatalf("trigger %s = %s kept %v", got.Name, got.Status(), got.KeptAt)
		}
	}
	if got := g.trigger(t, later.ID); got.Status() != domain.StatusActive {
		t.Fatalf("a trigger made after the removal was %s", got.Status())
	}
	if s := g.sched.Items["cron-trigger-"+cron.ID]; !s.Paused {
		t.Fatalf("schedule %+v left running", s)
	}
	if got := g.scalar(t, `SELECT status FROM stream_subscriptions WHERE trigger_id = $1`, stream.ID); got != domain.SubPaused {
		t.Fatalf("subscription %q", got)
	}
	if !g.stopped(t, mine) || g.stopped(t, theirs) {
		t.Fatalf("stopped: u1's %v, u2's %v", g.stopped(t, mine), g.stopped(t, theirs))
	}

	snapshot := `SELECT string_agg(id::text || is_active::text || coalesce(needs_new_owner_at::text, '') || updated_at::text, ',' ORDER BY id)
		FROM triggers WHERE workspace_id = $1`
	count := `SELECT count(*)::text FROM event_outbox WHERE workspace_id = $1`
	before, outbox := g.scalar(t, snapshot, g.ws.ID()), g.scalar(t, count, g.ws.ID())
	g.ended(t, identityapi.WorkStop, removed)
	if after, outboxAfter := g.scalar(t, snapshot, g.ws.ID()), g.scalar(t, count, g.ws.ID()); after != before || outboxAfter != outbox {
		t.Fatalf("the second stop changed triggers (%v) or queued events (%s -> %s)", after != before, outbox, outboxAfter)
	}
}

// A member back in the workspace before the relay acts on their removal keeps everything.
func TestARemovalOfAMemberWhoIsBackStopsNothing(t *testing.T) {
	g := newRemovalRig(t)
	tr := g.cron(t)
	_, src := g.source(t, "u1")
	for _, work := range []string{identityapi.WorkStop, identityapi.WorkKeep} {
		g.ended(t, work, time.Now())
		got := g.trigger(t, tr.ID)
		if got.Status() != domain.StatusActive || got.KeptAt != nil || g.stopped(t, src) {
			t.Fatalf("%s: trigger %s kept %v, source stopped %v", work, got.Status(), got.KeptAt, g.stopped(t, src))
		}
	}
}

func TestKeepingARemovedMembersWorkMarksTheirTriggersOnce(t *testing.T) {
	g := newRemovalRig(t)
	tr := g.cron(t)
	_, src := g.source(t, "u1")
	g.members.Gone["u1"] = true
	g.ended(t, identityapi.WorkKeep, time.Now())
	first := g.trigger(t, tr.ID)
	if first.KeptAt == nil || first.Status() != domain.StatusActive || g.stopped(t, src) {
		t.Fatalf("kept = %+v, source stopped %v", first, g.stopped(t, src))
	}
	g.ended(t, identityapi.WorkKeep, time.Now())
	if again := g.trigger(t, tr.ID); !again.KeptAt.Equal(*first.KeptAt) {
		t.Fatalf("kept again at %v, first at %v", again.KeptAt, first.KeptAt)
	}
}

func TestSwitchingOnATriggerWhoseCreatorIsGoneHandsItToTheCaller(t *testing.T) {
	g := newRemovalRig(t)
	tr := g.stream(t)
	g.choose(t, identityapi.WorkStop)
	g.members.Gone["u1"] = true
	g.ended(t, identityapi.WorkStop, time.Now())
	ctx, _ := storetest.Caller(context.Background(), g.ws, "u2")
	on, err := g.svc.Enable(ctx, tr.ID)
	if err != nil {
		t.Fatal(err)
	}
	if on.CreatedBy != "u2" || on.Status() != domain.StatusActive || on.KeptAt != nil || on.NeedsNewOwnerAt != nil {
		t.Fatalf("taken over = %+v", on)
	}
	if got := g.scalar(t, `SELECT created_by || ':' || status FROM stream_subscriptions WHERE trigger_id = $1`, tr.ID); got != "u2:active" {
		t.Fatalf("subscription %q", got)
	}
	if f := g.fire(t, tr.ID); f.Outcome == service.OutcomeSkipped {
		t.Fatalf("the new owner's trigger was skipped: %+v", f)
	}
	var took []map[string]any
	for _, r := range g.audit.recs {
		if r.Action == "trigger.take_over" && r.ResourceID == tr.ID && r.ActorID == "u2" {
			took = append(took, r.Metadata)
		}
	}
	if len(took) != 1 || took[0]["previous_owner"] != "u1" || took[0]["new_owner"] != "u2" {
		t.Fatalf("take-over audit %v", took)
	}

	theirs, _ := storetest.Caller(context.Background(), g.ws, "u3")
	present, err := g.svc.Create(theirs, cronNew(g.agent, true))
	if err != nil {
		t.Fatal(err)
	}
	if on, err := g.svc.Enable(ctx, present.ID); err != nil || on.CreatedBy != "u3" {
		t.Fatalf("switching on a present member's trigger took it over: %+v %v", on, err)
	}
}

func TestResumingAStoppedSourceHandsItToTheCallerWhenItsCreatorIsGone(t *testing.T) {
	g := newRemovalRig(t)
	stream, src := g.source(t, "u1")
	g.members.Gone["u1"] = true
	g.ended(t, identityapi.WorkStop, time.Now())
	if !g.stopped(t, src) {
		t.Fatal("source not stopped")
	}
	ctx, _ := storetest.Caller(context.Background(), g.ws, "u2")
	got, err := g.svc.ResumeSource(ctx, stream, src)
	if err != nil || got.StoppedAt != nil || got.CreatedBy != "u2" {
		t.Fatalf("resumed = %+v %v", got, err)
	}
	if g.stopped(t, src) {
		t.Fatal("source still stopped")
	}

	_, present := g.source(t, "u3")
	if _, err := g.db.Pool.Exec(g.ctx, `UPDATE stream_sources SET stopped_at = now() WHERE id = $1`, present); err != nil {
		t.Fatal(err)
	}
	streamOf := g.scalar(t, `SELECT stream_id::text FROM stream_sources WHERE id = $1`, present)
	if got, err := g.svc.ResumeSource(ctx, streamOf, present); err != nil || got.StoppedAt != nil || got.CreatedBy != "u3" {
		t.Fatalf("a present member's source = %+v %v", got, err)
	}
}

// A member's code, forwards and outside deliveries stop with their other work; a processor
// starts again, for whoever saves it.
func TestStoppingARemovedMembersWorkPausesTheirSubscriptions(t *testing.T) {
	g := newRemovalRig(t)
	in, err := g.svc.CreateStream(g.ctx, "in-"+uuid.NewString()[:6], "")
	if err != nil {
		t.Fatal(err)
	}
	out, err := g.svc.CreateStream(g.ctx, "out-"+uuid.NewString()[:6], "")
	if err != nil {
		t.Fatal(err)
	}
	const code = "def process(event):\n    return None\n"
	mine, err := g.svc.CreateProcessor(g.ctx, in.ID, []string{out.ID}, code, domain.EventFilter{})
	if err != nil {
		t.Fatal(err)
	}
	u2, _ := storetest.Caller(context.Background(), g.ws, "u2")
	theirs, err := g.svc.CreateProcessor(u2, in.ID, []string{out.ID}, code, domain.EventFilter{})
	if err != nil {
		t.Fatal(err)
	}
	status := func(id string) string {
		return g.scalar(t, `SELECT status || ' ' || created_by FROM stream_subscriptions WHERE id = $1`, id)
	}
	g.members.Gone["u1"] = true
	g.ended(t, identityapi.WorkKeep, time.Now())
	if got := status(mine.ID); got != "active u1" {
		t.Fatalf("kept work is %q", got)
	}
	g.ended(t, identityapi.WorkStop, time.Now())
	if got, other := status(mine.ID), status(theirs.ID); got != "paused u1" || other != "active u2" {
		t.Fatalf("u1's %q, u2's %q", got, other)
	}
	changed := code + "# reviewed\n"
	if _, err := g.svc.UpdateProcessor(u2, in.ID, mine.ID, service.ProcessorPatch{Code: &changed}); err != nil {
		t.Fatal(err)
	}
	if got := status(mine.ID); got != "active u2" {
		t.Fatalf("saved by u2 it is %q", got)
	}
	if fresh := g.scalar(t, `SELECT (started_at > created_at::timestamptz)::text FROM stream_subscriptions WHERE id = $1`, mine.ID); fresh != "true" {
		t.Fatal("it would run on events from while it was paused")
	}
}
