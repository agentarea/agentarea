package app

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/config"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/durable"
	kevents "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/events"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	ksecrets "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/secrets"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections"
	connectionsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
	identityapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/api"
	identitydomain "github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs"
	runsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	runsservice "github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/service"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams"
	streamsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/profiles/cluster/secrets"
)

// tupleGraph holds tuples. A workspace member may run every agent; a resource is usable through
// a connection_user tuple; anything else is allowed.
type tupleGraph struct {
	mu     sync.Mutex
	tuples []authz.Tuple
}

func (g *tupleGraph) has(t authz.Tuple) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Contains(g.tuples, t)
}

func (g *tupleGraph) Check(_ context.Context, subject, relation, objectType, objectID string) (bool, error) {
	switch {
	case objectType == authz.TypeWorkspace && relation == authz.RelMembers:
		return g.has(authz.Tuple{User: subject, Relation: relation, Object: authz.ObjectRef(objectType, objectID)}), nil
	case objectType == authz.TypeResource && relation == authz.CanUseConnection:
		return g.has(authz.Tuple{User: subject, Relation: authz.RelConnectionUser, Object: authz.ObjectRef(objectType, objectID)}), nil
	case objectType == authz.TypeResource && relation == authz.CanInvoke:
		g.mu.Lock()
		defer g.mu.Unlock()
		return slices.ContainsFunc(g.tuples, func(t authz.Tuple) bool { return t.User == subject && t.Relation == authz.RelMembers }), nil
	}
	return true, nil
}

func (g *tupleGraph) BatchCheck(ctx context.Context, items []authz.CheckItem) ([]bool, error) {
	out := make([]bool, len(items))
	for i, it := range items {
		ok, err := g.Check(ctx, it.Subject, it.Relation, it.ObjectType, it.ObjectID)
		if err != nil {
			return nil, err
		}
		out[i] = ok
	}
	return out, nil
}

func (g *tupleGraph) ListObjects(context.Context, string, string, string) ([]string, error) {
	return nil, nil
}

func (g *tupleGraph) Read(_ context.Context, q authz.Query) ([]authz.Tuple, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	var out []authz.Tuple
	for _, t := range g.tuples {
		if (q.ID == "" || t.Object == authz.ObjectRef(q.Type, q.ID)) && (q.Relation == "" || t.Relation == q.Relation) &&
			(q.User == "" || t.User == q.User) {
			out = append(out, t)
		}
	}
	return out, nil
}

func (g *tupleGraph) Write(_ context.Context, writes, deletes []authz.Tuple) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, w := range writes {
		if !slices.Contains(g.tuples, w) {
			g.tuples = append(g.tuples, w)
		}
	}
	for _, d := range deletes {
		g.tuples = slices.DeleteFunc(g.tuples, func(t authz.Tuple) bool { return t == d })
	}
	return nil
}

type knownPeople map[string]identitydomain.Identity

func (k knownPeople) Resolve(_ context.Context, ids []string) (map[string]identitydomain.Identity, error) {
	out := map[string]identitydomain.Identity{}
	for _, id := range ids {
		if p, ok := k[id]; ok {
			out[id] = p
		}
	}
	return out, nil
}

func (k knownPeople) Lookup(_ context.Context, id string) (*identitydomain.Identity, error) {
	if p, ok := k[id]; ok {
		return &p, nil
	}
	return nil, nil
}

// startedTasks records the runs a firing asks for.
type startedTasks struct {
	runsapi.Tasks
	mu  sync.Mutex
	req []runsapi.TaskRequest
}

func (s *startedTasks) Submit(_ context.Context, _ scope.Workspace, r runsapi.TaskRequest) (runsapi.TaskSubmitted, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.req = append(s.req, r)
	return runsapi.TaskSubmitted{TaskID: r.TaskID, Status: "running", ExecutionID: "task-" + r.TaskID}, nil
}

type cancelledWorkflows struct {
	durable.Executor
	ids []string
}

func (c *cancelledWorkflows) Cancel(_ context.Context, id string) error {
	c.ids = append(c.ids, id)
	return nil
}

type published struct{ topics []string }

func (p *published) Publish(_ context.Context, _ kevents.IntegrationEvent, topic string) error {
	p.topics = append(p.topics, topic)
	return nil
}

// removal is a workspace where bob set up a cron trigger on an agent, added a stream source,
// lent his personal MCP connection to the agent and has a run going.
type removal struct {
	m                                       *moduleSet
	d                                       db.Database
	graph                                   *tupleGraph
	ws                                      scope.Workspace
	owner                                   authn.Caller
	tasks                                   *startedTasks
	workflow                                *cancelledWorkflows
	agent, trigger, source, connection, run string
}

func newRemoval(t *testing.T) *removal {
	t.Helper()
	d := pulseDB(t)
	f, err := secrets.NewFactory(ksecrets.Config{Backend: ksecrets.BackendDatabase, EncryptionKey: "48pCGWLB98XVpxnYbIedmj9j43n2SXLAu8oCQePXx1g="}, http.DefaultClient)
	if err != nil {
		t.Fatal(err)
	}
	g := &tupleGraph{}
	r := &removal{d: d, graph: g, tasks: &startedTasks{}, workflow: &cancelledWorkflows{},
		agent: uuid.NewString(), trigger: uuid.NewString(), source: uuid.NewString(), connection: uuid.NewString(), run: uuid.NewString()}
	m := buildModules(newEdge(nil, authz.Admins{}), coreDeps{DB: d, Graph: g, Secrets: f, Outbound: testOutbound(t),
		Archives: storedArchives{d}, APIURL: "https://api.test", Lookup: mapLookup(nil), Connections: connections.LoadConfig(config.New(mapLookup(nil))),
		Directory: knownPeople{"bob": {UserID: "bob"}}, Log: slog.Default()})
	m.streamsDeps.Tasks = r.tasks
	m.streams = streams.New(m.streamsDeps)
	m.runsSurface = runs.NewSurface(runs.SurfaceDeps{Service: runsservice.SurfaceDeps{DB: d, Executor: r.workflow, Log: slog.Default()}})
	r.m = m
	if r.ws, err = scope.NewWorkspace(uuid.NewString(), "acme"); err != nil {
		t.Fatal(err)
	}
	r.owner = authn.Caller{Principal: authn.Principal{UserID: "owner", AdminWorkspaces: []string{r.ws.ID()}, AccessibleWorkspaces: []string{r.ws.ID()},
		Credential: &authn.Credential{Kind: authn.KindSession}}, Workspace: r.ws}
	for _, u := range []string{"owner", "bob"} {
		if err := authz.GrantWorkspaceMembership(context.Background(), g, r.ws.ID(), u); err != nil {
			t.Fatal(err)
		}
	}
	stream := uuid.NewString()
	for _, sql := range []struct {
		q    string
		args []any
	}{
		{`INSERT INTO workspaces (id, name, owner_user_id, slug) VALUES ($1, 'Acme', 'owner', 'acme')`, []any{r.ws.ID()}},
		{`INSERT INTO workspace_memberships (id, workspace_id, user_id, created_at, updated_at) VALUES (gen_random_uuid(), $1, 'bob', now(), now())`, []any{r.ws.ID()}},
		{`INSERT INTO agents (id, name, status, workspace_id, created_by, slug) VALUES ($1, 'Reporter', 'active', $2, 'owner', 'reporter')`, []any{r.agent, r.ws.ID()}},
		{`INSERT INTO triggers (id, name, description, agent_id, trigger_type, is_active, task_parameters, conditions, failure_threshold,
			consecutive_failures, cron_expression, timezone, workspace_id, created_by) VALUES
			($1, 'daily', '', $2, 'cron', true, '{"text": "summarise"}', '{}', 5, 0, '0 9 * * *', 'UTC', $3, 'bob')`, []any{r.trigger, r.agent, r.ws.ID()}},
		{`INSERT INTO streams (id, workspace_id, created_by, name, kind) VALUES ($1, $2, 'bob', 'inbox', 'custom')`, []any{stream, r.ws.ID()}},
		{`INSERT INTO stream_sources (id, workspace_id, created_by, stream_id, kind) VALUES ($1, $2, 'bob', $3, 'platform')`, []any{r.source, r.ws.ID(), stream}},
		{`WITH c AS (INSERT INTO connections (id, kind, name, workspace_id, created_by) VALUES ($1, 'mcp', 'crm', $2, 'bob') RETURNING id) INSERT INTO mcp_server_instances (id, server_spec_id, transport) SELECT id, 's', 'url' FROM c`, []any{r.connection, r.ws.ID()}},
		{`INSERT INTO tasks (id, agent_id, description, status, workspace_id, created_by, execution_id) VALUES ($1, $2, 'd', 'running', $3, 'bob', 'wf-bob')`, []any{r.run, r.agent, r.ws.ID()}},
	} {
		if err := d.Global().Write(context.Background(), func(ctx context.Context, q db.Querier) error {
			_, err := q.Exec(ctx, sql.q, sql.args...)
			return err
		}); err != nil {
			t.Fatalf("%v\n%s", err, sql.q)
		}
	}
	personal := authz.Tuple{User: authz.EveryUser, Relation: authz.RelPersonal, Object: authz.ObjectRef(authz.TypeResource, r.connection)}
	if err := g.Write(context.Background(), []authz.Tuple{personal}, nil); err != nil {
		t.Fatal(err)
	}
	if err := m.connections.Loans().Lend(context.Background(), r.connection, r.agent); err != nil {
		t.Fatal(err)
	}
	return r
}

func (r *removal) work(t *testing.T) identityapi.MemberWork {
	t.Helper()
	w, err := r.m.identity.Members().MemberWork(context.Background(), r.owner, "bob")
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func (r *removal) remove(t *testing.T, work string) {
	t.Helper()
	if _, err := r.m.identity.Members().RemoveMember(context.Background(), r.owner, "bob", work); err != nil {
		t.Fatal(err)
	}
	r.relay(t)
}

func (r *removal) relay(t *testing.T) {
	t.Helper()
	relay := kevents.NewRelay(r.d, &published{}, slog.Default(), kevents.RelayOptions{Handlers: r.m.outboxHandlers()})
	if _, err := relay.ProcessBatch(context.Background()); err != nil {
		t.Fatal(err)
	}
	var waiting int
	if err := r.d.Global().Write(context.Background(), func(ctx context.Context, q db.Querier) error {
		return q.QueryRow(ctx, `SELECT count(*) FROM event_outbox WHERE published_at IS NULL`).Scan(&waiting)
	}); err != nil || waiting != 0 {
		t.Fatalf("%d outbox rows left unhandled: %v", waiting, err)
	}
}

func (r *removal) fire(t *testing.T) streamsapi.TriggerFiring {
	t.Helper()
	f, err := r.m.streams.Scheduling().Fire(context.Background(), streamsapi.TriggerFire{TriggerID: r.trigger, OriginType: "trigger", OriginID: r.trigger})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// refusedAsNotLent is whether the agent's call through bob's connection meets the not-lent refusal.
func (r *removal) refusedAsNotLent(t *testing.T) bool {
	t.Helper()
	res, _ := r.m.connections.MCPTools().Call(context.Background(), connectionsapi.MCPCall{
		WorkspaceID: r.ws.ID(), AgentID: r.agent, InstanceID: r.connection, Tool: "search", Args: map[string]any{}})
	return strings.Contains(res.Error, "was not lent to this agent")
}

func (r *removal) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if err := r.d.Global().Write(context.Background(), func(ctx context.Context, q db.Querier) error {
		_, err := q.Exec(ctx, sql, args...)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func (r *removal) scalar(t *testing.T, sql string, args ...any) string {
	t.Helper()
	var v string
	if err := r.d.Global().Write(context.Background(), func(ctx context.Context, q db.Querier) error {
		return q.QueryRow(ctx, sql, args...).Scan(&v)
	}); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestRemovingAMemberWithStopStopsEverythingTheyOwn(t *testing.T) {
	r := newRemoval(t)
	if got := r.work(t); got != (identityapi.MemberWork{Triggers: 1, StreamSources: 1, LentConnections: 1, Runs: 1}) {
		t.Fatalf("work before = %+v", got)
	}
	if r.refusedAsNotLent(t) {
		t.Fatal("the lent connection was refused before the removal")
	}
	r.remove(t, identityapi.WorkStop)

	if f := r.fire(t); f.Outcome != "skipped" || len(r.tasks.req) != 0 {
		t.Fatalf("the stopped trigger fired: %+v %+v", f, r.tasks.req)
	}
	if got := r.scalar(t, `SELECT (NOT is_active AND needs_new_owner_at IS NOT NULL AND kept_at IS NULL)::text FROM triggers WHERE id = $1`, r.trigger); got != "true" {
		t.Fatal("the trigger is not parked for a new owner")
	}
	if got := r.scalar(t, `SELECT (stopped_at IS NOT NULL)::text FROM stream_sources WHERE id = $1`, r.source); got != "true" {
		t.Fatal("the stream source still runs")
	}
	if !r.refusedAsNotLent(t) {
		t.Fatal("the agent still calls through the removed member's personal connection")
	}
	if got := r.scalar(t, `SELECT status FROM tasks WHERE id = $1`, r.run); got != "cancelled" || !slices.Contains(r.workflow.ids, "wf-bob") {
		t.Fatalf("run %s, workflows cancelled %v", got, r.workflow.ids)
	}
	if got := r.scalar(t, `SELECT event_metadata->>'work' FROM audit_events WHERE action = 'member.remove'`); got != identityapi.WorkStop {
		t.Fatalf("audit work = %q", got)
	}
}

func TestRemovingAMemberWithKeepLeavesTheirWorkRunning(t *testing.T) {
	r := newRemoval(t)
	lent := uuid.NewString()
	r.exec(t, `WITH c AS (INSERT INTO connections (id, kind, name, workspace_id, created_by) VALUES ($1, 'mcp', 'bank', $2, 'owner') RETURNING id)
		INSERT INTO mcp_server_instances (id, server_spec_id, transport) SELECT id, 's', 'url' FROM c`, lent, r.ws.ID())
	if err := r.graph.Write(context.Background(), []authz.Tuple{authz.PersonLoan(lent, "bob")}, nil); err != nil {
		t.Fatal(err)
	}
	r.remove(t, identityapi.WorkKeep)

	f := r.fire(t)
	if f.Outcome != "reacted" || len(r.tasks.req) != 1 || r.tasks.req[0].UserID != "bob" {
		t.Fatalf("the kept trigger did not start its run as bob: %+v %+v", f, r.tasks.req)
	}
	if got := r.scalar(t, `SELECT kept_by FROM triggers WHERE id = $1`, r.trigger); got != "owner" {
		t.Fatalf("kept by %q", got)
	}
	if got := r.scalar(t, `SELECT (stopped_at IS NULL)::text FROM stream_sources WHERE id = $1`, r.source); got != "true" {
		t.Fatal("the stream source was stopped")
	}
	if r.refusedAsNotLent(t) {
		t.Fatal("the kept loan was refused")
	}
	if got := r.scalar(t, `SELECT status FROM tasks WHERE id = $1`, r.run); got != "running" || len(r.workflow.ids) != 0 {
		t.Fatalf("run %s, workflows cancelled %v", got, r.workflow.ids)
	}
	if r.graph.has(authz.WorkspaceMembership(r.ws.ID(), "bob")) {
		t.Fatal("bob is still a member in the graph")
	}
	if r.graph.has(authz.PersonLoan(lent, "bob")) {
		t.Fatal("bob would come back to the connection he was lent")
	}
}

// Keep is written with the membership's end: a tick between the removal and the relay fires.
func TestAKeptTriggerFiresBeforeTheRelayRuns(t *testing.T) {
	r := newRemoval(t)
	if _, err := r.m.identity.Members().RemoveMember(context.Background(), r.owner, "bob", identityapi.WorkKeep); err != nil {
		t.Fatal(err)
	}
	if f := r.fire(t); f.Outcome != "reacted" || len(r.tasks.req) != 1 {
		t.Fatalf("firing %+v, runs %+v", f, r.tasks.req)
	}
}

func TestAnUnkeptTriggerOfAGoneCreatorIsParkedAtFireTime(t *testing.T) {
	r := newRemoval(t)
	r.exec(t, `DELETE FROM workspace_memberships WHERE workspace_id = $1 AND user_id = 'bob'`, r.ws.ID())
	f := r.fire(t)
	if f.Outcome != "skipped" || !strings.HasPrefix(f.Reason, "needs_owner:") || len(r.tasks.req) != 0 {
		t.Fatalf("firing %+v, runs %+v", f, r.tasks.req)
	}
	if got := r.scalar(t, `SELECT status || ':' || coalesce(error_message, '') FROM trigger_executions WHERE trigger_id = $1`, r.trigger); got != "skipped:"+f.Reason {
		t.Fatalf("execution %q", got)
	}
}

// A member re-invited before the relay acts on their removal keeps everything they own.
func TestStoppingTheWorkOfAMemberWhoIsBackStopsNothing(t *testing.T) {
	r := newRemoval(t)
	if _, err := r.m.identity.Members().RemoveMember(context.Background(), r.owner, "bob", identityapi.WorkStop); err != nil {
		t.Fatal(err)
	}
	r.exec(t, `INSERT INTO workspace_memberships (id, workspace_id, user_id, created_at, updated_at) VALUES (gen_random_uuid(), $1, 'bob', now(), now())`, r.ws.ID())
	r.relay(t)
	if got := r.scalar(t, `SELECT is_active::text FROM triggers WHERE id = $1`, r.trigger); got != "true" {
		t.Fatal("the trigger of a member who is back was parked")
	}
	if got := r.scalar(t, `SELECT (stopped_at IS NULL)::text FROM stream_sources WHERE id = $1`, r.source); got != "true" {
		t.Fatal("the source of a member who is back was stopped")
	}
	if r.refusedAsNotLent(t) {
		t.Fatal("the loan of a member who is back was withdrawn")
	}
	if got := r.scalar(t, `SELECT status FROM tasks WHERE id = $1`, r.run); got != "running" || len(r.workflow.ids) != 0 {
		t.Fatalf("run %s, workflows cancelled %v", got, r.workflow.ids)
	}
}

// What the member made after the removal was queued is not part of it.
func TestStoppingTheWorkLeavesWhatTheMemberMadeAfterTheRemoval(t *testing.T) {
	r := newRemoval(t)
	if _, err := r.m.identity.Members().RemoveMember(context.Background(), r.owner, "bob", identityapi.WorkStop); err != nil {
		t.Fatal(err)
	}
	later, run := uuid.NewString(), uuid.NewString()
	r.exec(t, `INSERT INTO triggers (id, name, description, agent_id, trigger_type, is_active, task_parameters, conditions, failure_threshold,
		consecutive_failures, workspace_id, created_by, created_at) VALUES
		($1, 'later', '', $2, 'cron', true, '{"text": "x"}', '{}', 5, 0, $3, 'bob', (now() AT TIME ZONE 'UTC') + interval '1 hour')`, later, r.agent, r.ws.ID())
	r.exec(t, `INSERT INTO tasks (id, agent_id, description, status, workspace_id, created_by, execution_id, created_at)
		VALUES ($1, $2, 'd', 'running', $3, 'bob', 'wf-later', (now() AT TIME ZONE 'UTC') + interval '1 hour')`, run, r.agent, r.ws.ID())
	r.relay(t)
	if got := r.scalar(t, `SELECT is_active::text FROM triggers WHERE id = $1`, r.trigger); got != "false" {
		t.Fatal("the trigger from before the removal still runs")
	}
	if got := r.scalar(t, `SELECT is_active::text FROM triggers WHERE id = $1`, later); got != "true" {
		t.Fatal("a trigger made after the removal was parked")
	}
	if got := r.scalar(t, `SELECT status FROM tasks WHERE id = $1`, run); got != "running" {
		t.Fatalf("a run started after the removal is %s", got)
	}
}

// A stop the relay had not reached when the member came back and was removed again with keep
// does nothing: only the latest removal acts.
func TestAnOlderStopDoesNotOverrideALaterKeep(t *testing.T) {
	r := newRemoval(t)
	if _, err := r.m.identity.Members().RemoveMember(context.Background(), r.owner, "bob", identityapi.WorkStop); err != nil {
		t.Fatal(err)
	}
	r.exec(t, `INSERT INTO workspace_memberships (id, workspace_id, user_id, created_at, updated_at) VALUES (gen_random_uuid(), $1, 'bob', now(), now())`, r.ws.ID())
	if _, err := r.m.identity.Members().RemoveMember(context.Background(), r.owner, "bob", identityapi.WorkKeep); err != nil {
		t.Fatal(err)
	}
	r.relay(t)
	if got := r.scalar(t, `SELECT (is_active AND kept_at IS NOT NULL)::text FROM triggers WHERE id = $1`, r.trigger); got != "true" {
		t.Fatal("the older stop parked a trigger the later removal kept")
	}
	if got := r.scalar(t, `SELECT (stopped_at IS NULL)::text FROM stream_sources WHERE id = $1`, r.source); got != "true" {
		t.Fatal("the older stop stopped the source")
	}
	if r.refusedAsNotLent(t) {
		t.Fatal("the older stop withdrew the loan")
	}
	if got := r.scalar(t, `SELECT status FROM tasks WHERE id = $1`, r.run); got != "running" || len(r.workflow.ids) != 0 {
		t.Fatalf("run %s, workflows cancelled %v", got, r.workflow.ids)
	}
}
