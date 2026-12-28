package service_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/events"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	runsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/service"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/store"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/store/storetest"
)

type outcomeTasks struct {
	mu    sync.Mutex
	tasks map[string]runsapi.OutcomeTask
}

func (o *outcomeTasks) put(t runsapi.OutcomeTask) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.tasks == nil {
		o.tasks = map[string]runsapi.OutcomeTask{}
	}
	o.tasks[t.ID] = t
}

func (o *outcomeTasks) OutcomeTask(_ context.Context, _ scope.Workspace, id string) (runsapi.OutcomeTask, bool, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	t, ok := o.tasks[id]
	return t, ok, nil
}

type outcomeRig struct {
	*fireRig
	db       storetest.DB
	outcomes *outcomeTasks
	bus      *storetest.Bus
	graph    *storetest.Graph
}

func newOutcomeRig(t *testing.T) *outcomeRig {
	t.Helper()
	pool := storetest.Pool(t)
	ws := storetest.Workspace(t, pool)
	ctx, _ := storetest.Caller(context.Background(), ws, "u1")
	g := &fireRig{ctx: ctx, ws: ws, tasks: &storetest.Tasks{}, firing: &storetest.FiringTasks{}, agent: uuid.NewString()}
	g.known = map[string]bool{g.agent: true}
	r := &outcomeRig{fireRig: g, db: storetest.DB{Pool: pool}, outcomes: &outcomeTasks{}, bus: &storetest.Bus{}, graph: &storetest.Graph{AllowAll: true}}
	g.svc = service.New(service.Deps{Members: storetest.Members{}, Blocks: storetest.Blocks{}, Archives: storetest.Archives{},
		DB: r.db, Graph: r.graph, Agents: storetest.Agents{Known: g.known},
		Schedules: &storetest.Schedules{}, TriggerQueue: "trigger-schedules", Tasks: g.tasks, FiringTasks: g.firing,
		Broker: &storetest.Broker{}, Settings: service.DefaultSettings(), TaskOutcomes: r.outcomes,
		Bus: r.bus, Dedup: &storetest.Dedup{}, Quota: &storetest.Quota{},
	})
	return r
}

// fired fires the trigger and registers the task it started as one a trigger started.
func (r *outcomeRig) fired(t *testing.T, tr domain.Trigger) string {
	t.Helper()
	f := r.fire(t, tr.ID)
	if f.TaskID == "" {
		t.Fatalf("firing started no task: %+v", f)
	}
	r.outcomes.put(runsapi.OutcomeTask{ID: f.TaskID, AgentID: r.agent, Owner: "u1", OriginType: "trigger", OriginID: tr.ID})
	return f.TaskID
}

func (r *outcomeRig) taskEvent(kind, task string, data map[string]any) events.IntegrationEvent {
	return events.IntegrationEvent{
		ID: uuid.NewString(), Type: kind, Subject: task, Time: time.Now().UTC(), Data: data,
		Extensions: map[string]string{"workspace": r.ws.ID()},
	}
}

func (r *outcomeRig) trigger(t *testing.T, id string) domain.Trigger {
	t.Helper()
	got, err := r.svc.Trigger(r.ctx, r.ws, id)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestFailedRunsCountOnceAndSwitchTheTriggerOff(t *testing.T) {
	r := newOutcomeRig(t)
	tr := r.cron(t, true, 2)
	first := r.fired(t, tr)
	failed := r.taskEvent(service.TaskFailed, first, map[string]any{"error": "model refused"})
	for range 2 {
		if err := r.svc.CountTaskOutcome(r.ctx, failed); err != nil {
			t.Fatal(err)
		}
	}
	if got := r.trigger(t, tr.ID); got.Consecutive != 1 || !got.IsActive {
		t.Fatalf("a redelivered failure counted twice: %+v", got)
	}
	second := r.fired(t, tr)
	if err := r.svc.CountTaskOutcome(r.ctx, r.taskEvent(service.TaskFailed, second, nil)); err != nil {
		t.Fatal(err)
	}
	if got := r.trigger(t, tr.ID); got.Consecutive != 2 || got.IsActive {
		t.Fatalf("the threshold did not switch the trigger off: %+v", got)
	}
}

// announced are the trigger's failure events in the outbox, in order: type, failures so far, task, error.
func (r *outcomeRig) announced(t *testing.T, id string) []string {
	t.Helper()
	var out []string
	if err := r.db.Pool.QueryRow(r.ctx, `SELECT coalesce(array_agg(concat_ws(' ', event_type, payload::jsonb->'data'->>'consecutive_failures',
			payload::jsonb->'data'->>'task_id', payload::jsonb->'data'->>'error') ORDER BY created_at), '{}')
		FROM event_outbox WHERE event_type IN ('trigger.failing', 'trigger.auto_disabled')
		AND payload::jsonb->'data'->>'workspace_id' = $1 AND aggregate_id = $2`, r.ws.ID(), id).Scan(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestARunOfFailuresIsAnnouncedWhenItStartsAndWhenTheTriggerGoesOff(t *testing.T) {
	r := newOutcomeRig(t)
	tr := r.cron(t, true, 3)
	end := func(kind string) string {
		task := r.fired(t, tr)
		if err := r.svc.CountTaskOutcome(r.ctx, r.taskEvent(kind, task, map[string]any{"error": "model refused"})); err != nil {
			t.Fatal(err)
		}
		return task
	}
	want := []string{"trigger.failing 1 " + end(service.TaskFailed) + " model refused"}
	end(service.TaskFailed)
	if got := r.announced(t, tr.ID); !slices.Equal(got, want) {
		t.Fatalf("two failures in a row announced %q", got)
	}
	end(service.TaskCompleted)
	want = append(want, "trigger.failing 1 "+end(service.TaskFailed)+" model refused")
	end(service.TaskFailed)
	want = append(want, "trigger.auto_disabled 3 "+end(service.TaskFailed)+" model refused")
	if got := r.announced(t, tr.ID); !slices.Equal(got, want) {
		t.Fatalf("after recovering and failing for good: %q", got)
	}
}

func TestAFailureNamesWhoRanTheTriggerByHand(t *testing.T) {
	r := newOutcomeRig(t)
	tr := r.cron(t, true, 3)
	f, err := r.svc.Fire(r.ctx, r.ws, service.FireRequest{TriggerID: tr.ID, FiredBy: "u2", Actor: "u2"})
	if err != nil || f.TaskID == "" {
		t.Fatalf("%+v %v", f, err)
	}
	started := r.tasks.Requests[len(r.tasks.Requests)-1]
	r.outcomes.put(runsapi.OutcomeTask{ID: f.TaskID, Owner: "u2", OriginType: "trigger", OriginID: tr.ID, Parameters: started.Parameters})
	if err := r.svc.CountTaskOutcome(r.ctx, r.taskEvent(service.TaskFailed, f.TaskID, nil)); err != nil {
		t.Fatal(err)
	}
	var by string
	if err := r.db.Pool.QueryRow(r.ctx, `SELECT payload::jsonb->'data'->>'fired_by' FROM event_outbox
		WHERE event_type = 'trigger.failing' AND aggregate_id = $1`, tr.ID).Scan(&by); err != nil || by != "u2" {
		t.Fatalf("fired_by %q: %v", by, err)
	}
}

func TestCompletedRunResetsTheCount(t *testing.T) {
	r := newOutcomeRig(t)
	tr := r.cron(t, true, 5)
	failed := r.fired(t, tr)
	if err := r.svc.CountTaskOutcome(r.ctx, r.taskEvent(service.TaskFailed, failed, nil)); err != nil {
		t.Fatal(err)
	}
	ok := r.fired(t, tr)
	if err := r.svc.CountTaskOutcome(r.ctx, r.taskEvent(service.TaskCompleted, ok, nil)); err != nil {
		t.Fatal(err)
	}
	if got := r.trigger(t, tr.ID); got.Consecutive != 0 || !got.IsActive {
		t.Fatalf("a completed run did not reset the count: %+v", got)
	}
}

func TestOutcomesThatDoNotCount(t *testing.T) {
	r := newOutcomeRig(t)
	tr := r.cron(t, true, 1)
	task := r.fired(t, tr)
	if err := r.svc.CountTaskOutcome(r.ctx, r.taskEvent(service.TaskCancelled, task, nil)); err != nil {
		t.Fatal(err)
	}
	api := uuid.NewString()
	r.outcomes.put(runsapi.OutcomeTask{ID: api, Owner: "u1", OriginType: "api"})
	if err := r.svc.CountTaskOutcome(r.ctx, r.taskEvent(service.TaskFailed, api, nil)); err != nil {
		t.Fatal(err)
	}
	if err := r.svc.CountTaskOutcome(r.ctx, r.taskEvent(service.TaskFailed, uuid.NewString(), nil)); err != nil {
		t.Fatal(err)
	}
	if got := r.trigger(t, tr.ID); got.Consecutive != 0 || !got.IsActive {
		t.Fatalf("an outcome that does not count counted: %+v", got)
	}
}

func TestFailureBeforeItsFiringIsRedelivered(t *testing.T) {
	r := newOutcomeRig(t)
	tr := r.cron(t, true, 5)
	early := uuid.NewString()
	r.outcomes.put(runsapi.OutcomeTask{ID: early, Owner: "u1", OriginType: "trigger", OriginID: tr.ID})
	err := r.svc.CountTaskOutcome(r.ctx, r.taskEvent(service.TaskFailed, early, nil))
	if !errors.Is(err, store.ErrFiringNotRecorded) {
		t.Fatalf("err = %v", err)
	}
}

func TestTaskEventWithoutScopeIsUnprocessable(t *testing.T) {
	r := newOutcomeRig(t)
	e := r.taskEvent(service.TaskFailed, "not-a-task", nil)
	if err := r.svc.CountTaskOutcome(r.ctx, e); !errors.Is(err, events.ErrUnprocessable) {
		t.Fatalf("no task: %v", err)
	}
	e = r.taskEvent(service.TaskCompleted, uuid.NewString(), nil)
	e.Extensions = nil
	if err := r.svc.ProjectTaskEvent(r.ctx, e); !errors.Is(err, events.ErrUnprocessable) {
		t.Fatalf("no workspace: %v", err)
	}
}

func TestTaskOutcomesReachThePlatformStream(t *testing.T) {
	r := newOutcomeRig(t)
	task := uuid.NewString()
	r.outcomes.put(runsapi.OutcomeTask{ID: task, AgentID: r.agent, Owner: "u1", OriginType: "api", CorrelationID: "corr-1", Depth: 1})
	long := strings.Repeat("x", 600)
	done := r.taskEvent(service.TaskCompleted, task, map[string]any{"result": long, "total_cost": "0.25"})
	for range 2 {
		if err := r.svc.ProjectTaskEvent(r.ctx, done); err != nil {
			t.Fatal(err)
		}
	}
	asked := r.taskEvent(service.ApprovalRequested, task, map[string]any{"escalation_id": "esc-1", "tool_name": "shell", "message": "may I?"})
	again := asked
	again.ID = uuid.NewString()
	for _, e := range []events.IntegrationEvent{asked, again, r.taskEvent("task.progress", task, nil)} {
		if err := r.svc.ProjectTaskEvent(r.ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	got := r.bus.Events()
	if len(got) != 2 {
		t.Fatalf("published %d events, want the completion and one approval: %+v", len(got), got)
	}
	ev := got[0].Event
	inner, _ := ev.Data["body"].(map[string]any)
	if ev.Type != service.TaskCompleted || inner["status"] != "completed" || inner["task_id"] != task || inner["cost"] != "0.25" ||
		ev.CorrelationID != "corr-1" || ev.CausationID != done.ID || ev.Extensions["depth"] != "2" || ev.Subject != task {
		t.Fatalf("completion = %+v", ev)
	}
	if res, _ := inner["result"].(string); len([]rune(res)) != 501 || !strings.HasSuffix(res, "…") {
		t.Fatalf("result summary = %q", res)
	}
	if ev.Extensions["sender"] != r.agent {
		t.Fatalf("completion names agent %q", ev.Extensions["sender"])
	}
	approval := got[1].Event
	if approval.Type != service.ApprovalRequested || approval.Extensions["eventkey"] != "approval:esc-1" {
		t.Fatalf("approval = %+v", approval)
	}
	if got := service.PlatformEventSummary(approval.Data["body"].(map[string]any)); got == nil || *got != "shell: may I?" {
		t.Fatalf("approval says %v", got)
	}
	owners := 0
	for _, w := range r.graph.Writes {
		if w.User == authz.UserSubject(service.PlatformPrincipal) {
			owners++
		}
	}
	if owners == 0 {
		t.Fatalf("the platform stream was not granted to its creator: %+v", r.graph.Writes)
	}
	streams := map[string]bool{}
	for _, p := range got {
		streams[p.Topic] = true
	}
	if len(streams) != 1 {
		t.Fatalf("events went to %d partitions of different streams: %v", len(streams), streams)
	}
}

func TestPlatformEventShape(t *testing.T) {
	d := service.PlatformEventData(service.TaskFailed, "failed", "t1", "a1", map[string]any{
		"error": "boom", "failure_reason": map[string]any{"code": "x<y"}, "total_cost": nil,
	})
	if d["error"] != "boom" || d["failure_reason"] != `{"code":"x<y"}` || d["status"] != "failed" {
		t.Fatalf("failed = %v", d)
	}
	if _, ok := d["cost"]; ok {
		t.Fatalf("a null cost was kept: %v", d)
	}
	q := service.PlatformEventData(service.InputRequest, "waiting_for_input", "t1", "a1", map[string]any{"question": "which?"})
	if q["question"] != "which?" {
		t.Fatalf("input = %v", q)
	}
	for _, c := range []struct {
		body map[string]any
		want string
	}{
		{d, "boom"},
		{q, "which?"},
		{map[string]any{"kind": service.TaskFailed, "failure_reason": "quota"}, "quota"},
		{map[string]any{"kind": service.TaskCompleted, "result": "line one\n\n  line two"}, "line one line two"},
		{map[string]any{"kind": service.ApprovalRequested, "tool_name": "send_email"}, "send_email"},
	} {
		got := service.PlatformEventSummary(c.body)
		if got == nil || *got != c.want {
			t.Fatalf("summary of %v = %v, want %q", c.body, got, c.want)
		}
	}
	if got := service.PlatformEventSummary(map[string]any{"kind": service.TaskCancelled}); got != nil {
		t.Fatalf("a cancellation without a reason says %q", *got)
	}
	for _, c := range []struct {
		kind string
		data map[string]any
		want string
	}{
		{service.ApprovalRequested, map[string]any{"escalation_id": "e1"}, "approval:e1"},
		{service.InputRequest, map[string]any{"input_request_id": "i1"}, "input:i1"},
		{service.InputRequest, map[string]any{"escalation_id": "e1"}, "ev"},
		{service.TaskCompleted, nil, "ev"},
	} {
		if got := service.PlatformEventKey(c.kind, "ev", c.data); got != c.want {
			t.Fatalf("%s %v key = %q want %q", c.kind, c.data, got, c.want)
		}
	}
}
