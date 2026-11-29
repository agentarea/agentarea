package service_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	identityapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/service"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/store/storetest"
)

// removalRig is a workspace whose member u1 set up triggers on an agent, over a graph the
// test takes their access away in.
type removalRig struct {
	ctx   context.Context
	ws    scope.Workspace
	db    storetest.DB
	svc   *service.Service
	graph *storetest.Graph
	sched *storetest.Schedules
	tasks *storetest.Tasks
	agent string
}

func newRemovalRig(t *testing.T) *removalRig {
	t.Helper()
	pool := storetest.Pool(t)
	ws := storetest.Workspace(t, pool)
	ctx, _ := storetest.Caller(context.Background(), ws, "u1")
	g := &removalRig{ctx: ctx, ws: ws, db: storetest.DB{Pool: pool}, graph: &storetest.Graph{AllowAll: true}, sched: &storetest.Schedules{},
		tasks: &storetest.Tasks{}, agent: uuid.NewString()}
	g.svc = service.New(service.Deps{
		DB: storetest.DB{Pool: pool}, Graph: g.graph, Agents: storetest.Agents{Known: map[string]bool{g.agent: true}},
		Schedules: g.sched, TriggerQueue: "trigger-schedules", Tasks: g.tasks, FiringTasks: &storetest.FiringTasks{},
		Owners: storetest.Owners{ID: "owner"}, Broker: &storetest.Broker{}, Settings: service.DefaultSettings(),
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

// revoke leaves u1 in the graph only as what member says, with no execute on the agent.
func (g *removalRig) revoke(member bool) {
	g.graph.AllowAll = false
	if member {
		g.graph.Grant(authz.UserSubject("u1"), authz.RelMembers, g.ws.ID())
	}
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

func (g *removalRig) ended(t *testing.T, work string) {
	t.Helper()
	if err := g.db.Write(g.ctx, g.ws, func(ctx context.Context, s db.Session) error {
		return g.svc.MembershipEndedHandler(ctx, s, identityapi.MembershipEnded{WorkspaceID: g.ws.ID(), UserID: "u1", Work: work, RemovedBy: "owner"})
	}); err != nil {
		t.Fatal(err)
	}
}

func (g *removalRig) choose(t *testing.T, work string) {
	t.Helper()
	if err := g.db.Write(g.ctx, g.ws, func(ctx context.Context, s db.Session) error {
		return g.svc.RecordRemovalChoice(ctx, s, "u1", "owner", work)
	}); err != nil {
		t.Fatal(err)
	}
}

func (g *removalRig) source(t *testing.T, createdBy string) string {
	t.Helper()
	st, err := g.svc.CreateStream(g.ctx, "s-"+uuid.NewString()[:6], "")
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.NewString()
	if _, err := g.db.Pool.Exec(g.ctx, `INSERT INTO stream_sources (id, workspace_id, created_by, stream_id, kind) VALUES ($1, $2, $3, $4, 'platform')`,
		id, g.ws.ID(), createdBy, st.ID); err != nil {
		t.Fatal(err)
	}
	return id
}

func (g *removalRig) stopped(t *testing.T, id string) bool {
	t.Helper()
	var stopped bool
	if err := g.db.Pool.QueryRow(g.ctx, `SELECT stopped_at IS NOT NULL FROM stream_sources WHERE id = $1`, id).Scan(&stopped); err != nil {
		t.Fatal(err)
	}
	return stopped
}

func TestATriggerWhoseCreatorLeftIsParkedNotFired(t *testing.T) {
	for _, member := range []bool{false, true} {
		g := newRemovalRig(t)
		tr := g.cron(t)
		g.revoke(member)
		f := g.fire(t, tr.ID)
		if f.Outcome != service.OutcomeSkipped || !strings.HasPrefix(f.Reason, "needs_owner: u1, who set this trigger up") ||
			f.Execution == nil || f.Execution.Status != service.ExecSkipped || f.Execution.ErrorMessage == nil || *f.Execution.ErrorMessage != f.Reason {
			t.Fatalf("member=%v: firing = %+v", member, f)
		}
		if n := len(g.tasks.Submitted()); n != 0 {
			t.Fatalf("member=%v: %d tasks started", member, n)
		}
		if got := g.trigger(t, tr.ID); got.Status() != domain.StatusNeedsOwner {
			t.Fatalf("member=%v: status %s", member, got.Status())
		}
		if s := g.sched.Items["cron-trigger-"+tr.ID]; !s.Paused {
			t.Fatalf("member=%v: schedule %+v left running", member, s)
		}
	}
}

func TestAManualFireIsNotCheckedAgainstTheCreator(t *testing.T) {
	g := newRemovalRig(t)
	tr := g.cron(t)
	g.graph.AllowAll = false
	execute, _ := authz.RelationForPermission("execute")
	g.graph.Grant(authz.UserSubject("u2"), execute, g.agent)
	ctx, _ := storetest.Caller(context.Background(), g.ws, "u2")
	f, err := g.svc.Fire(ctx, g.ws, service.FireRequest{TriggerID: tr.ID, FiredBy: "u2", Actor: "u2"})
	if err != nil || f.Outcome != service.OutcomeReacted {
		t.Fatalf("manual fire = %+v %v", f, err)
	}
}

func TestAKeptTriggerOfARemovedCreatorFires(t *testing.T) {
	g := newRemovalRig(t)
	tr := g.cron(t)
	g.choose(t, identityapi.WorkKeep)
	g.revoke(false)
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
	cron := g.cron(t)
	st, err := g.svc.CreateStream(g.ctx, "orders", "")
	if err != nil {
		t.Fatal(err)
	}
	stream, err := g.svc.Create(g.ctx, domain.NewTrigger{Name: "on order", AgentID: g.agent, Type: domain.TypeStream, StreamID: &st.ID,
		Enabled: true, FailureThreshold: 5, TaskParameters: map[string]any{"text": "handle"}})
	if err != nil {
		t.Fatal(err)
	}
	mine, theirs := g.source(t, "u1"), g.source(t, "u2")
	if triggers, sources, err := g.svc.MemberWork(g.ctx, g.ws, "u1"); err != nil || triggers != 2 || sources != 1 {
		t.Fatalf("work = %d triggers %d sources %v", triggers, sources, err)
	}
	g.choose(t, identityapi.WorkKeep)
	g.choose(t, identityapi.WorkStop)
	g.ended(t, identityapi.WorkStop)
	for _, id := range []string{cron.ID, stream.ID} {
		got := g.trigger(t, id)
		if got.Status() != domain.StatusNeedsOwner || got.KeptAt != nil {
			t.Fatalf("trigger %s = %s kept %v", got.Name, got.Status(), got.KeptAt)
		}
	}
	if s := g.sched.Items["cron-trigger-"+cron.ID]; !s.Paused {
		t.Fatalf("schedule %+v left running", s)
	}
	var sub string
	if err := g.db.Pool.QueryRow(g.ctx, `SELECT status FROM stream_subscriptions WHERE trigger_id = $1`, stream.ID).Scan(&sub); err != nil || sub != domain.SubPaused {
		t.Fatalf("subscription %q %v", sub, err)
	}
	if !g.stopped(t, mine) || g.stopped(t, theirs) {
		t.Fatalf("stopped: u1's %v, u2's %v", g.stopped(t, mine), g.stopped(t, theirs))
	}
	if triggers, sources, err := g.svc.MemberWork(g.ctx, g.ws, "u1"); err != nil || triggers != 0 || sources != 0 {
		t.Fatalf("work after stop = %d triggers %d sources %v", triggers, sources, err)
	}
	if f := g.fire(t, cron.ID); f.Outcome != service.OutcomeSkipped || len(g.tasks.Submitted()) != 0 {
		t.Fatalf("a stopped trigger fired: %+v", f)
	}

	var before string
	snapshot := `SELECT string_agg(id::text || is_active::text || coalesce(needs_new_owner_at::text, '') || updated_at::text, ',' ORDER BY id)
		FROM triggers WHERE workspace_id = $1`
	if err := g.db.Pool.QueryRow(g.ctx, snapshot, g.ws.ID()).Scan(&before); err != nil {
		t.Fatal(err)
	}
	var outbox int
	count := `SELECT count(*) FROM event_outbox WHERE workspace_id = $1`
	if err := g.db.Pool.QueryRow(g.ctx, count, g.ws.ID()).Scan(&outbox); err != nil {
		t.Fatal(err)
	}
	g.ended(t, identityapi.WorkStop)
	var after string
	var outboxAfter int
	if err := g.db.Pool.QueryRow(g.ctx, snapshot, g.ws.ID()).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if err := g.db.Pool.QueryRow(g.ctx, count, g.ws.ID()).Scan(&outboxAfter); err != nil {
		t.Fatal(err)
	}
	if after != before || outboxAfter != outbox {
		t.Fatalf("the second stop changed triggers (%v) or queued events (%d -> %d)", after != before, outbox, outboxAfter)
	}
}

func TestKeepingARemovedMembersWorkMarksTheirTriggersOnce(t *testing.T) {
	g := newRemovalRig(t)
	tr := g.cron(t)
	src := g.source(t, "u1")
	g.ended(t, identityapi.WorkKeep)
	first := g.trigger(t, tr.ID)
	if first.KeptAt == nil || first.Status() != domain.StatusActive || g.stopped(t, src) {
		t.Fatalf("kept = %+v, source stopped %v", first, g.stopped(t, src))
	}
	g.ended(t, identityapi.WorkKeep)
	if again := g.trigger(t, tr.ID); !again.KeptAt.Equal(*first.KeptAt) {
		t.Fatalf("kept again at %v, first at %v", again.KeptAt, first.KeptAt)
	}
}
