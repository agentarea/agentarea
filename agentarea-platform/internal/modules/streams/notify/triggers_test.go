package notify_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/events"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	identityapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/notify"
)

type sent struct {
	to   string
	mail identityapi.Mail
}

// rig is every port of the handler: one agent, its triggers, who may read it, and the mail sent.
type rig struct {
	ws       scope.Workspace
	agent    string
	triggers map[string]domain.Trigger
	readers  map[string]bool
	hidden   map[string]bool
	down     error
	refuse   error
	sending  func()
	mail     []sent
	held     map[string]bool
}

func newRig(t *testing.T) *rig {
	t.Helper()
	ws, err := scope.NewWorkspace(uuid.NewString(), "")
	if err != nil {
		t.Fatal(err)
	}
	return &rig{ws: ws, agent: uuid.NewString(), triggers: map[string]domain.Trigger{},
		readers: map[string]bool{"User:alice": true}, held: map[string]bool{}}
}

func (r *rig) Trigger(_ context.Context, ws scope.Workspace, id string) (domain.Trigger, error) {
	t, ok := r.triggers[id]
	if !ok || ws.ID() != r.ws.ID() {
		return domain.Trigger{}, domain.ErrNotFound
	}
	return t, nil
}

func (r *rig) Check(_ context.Context, subject, relation, objectType, objectID string) (bool, error) {
	return relation == authz.CanRead && objectType == authz.TypeResource && r.readers[subject] && !r.hidden[objectID], r.down
}

func (r *rig) AgentNames(context.Context, scope.Workspace, []string) (map[string]string, error) {
	return map[string]string{r.agent: "Support bot"}, nil
}

func (r *rig) Slug(context.Context, string) (string, error) { return "acme", nil }

func (r *rig) MailUser(_ context.Context, to string, m identityapi.Mail) error {
	if r.sending != nil {
		r.sending()
	}
	if r.refuse != nil {
		return r.refuse
	}
	r.mail = append(r.mail, sent{to, m})
	return nil
}

func (r *rig) Claim(_ context.Context, key string, _ time.Duration) (bool, error) {
	if r.held[key] {
		return false, nil
	}
	r.held[key] = true
	return true, nil
}

func (r *rig) Keep(ctx context.Context, key string) error {
	r.held[key] = ctx.Err() == nil
	return ctx.Err()
}

func (r *rig) Contains(_ context.Context, key string) (bool, error) { return r.held[key], nil }

func (r *rig) Release(ctx context.Context, key string) error {
	if ctx.Err() == nil {
		delete(r.held, key)
	}
	return ctx.Err()
}

func (r *rig) trigger(name, owner string) string {
	id := uuid.NewString()
	r.triggers[id] = domain.Trigger{ID: id, Name: name, AgentID: r.agent, CreatedBy: owner, Consecutive: 1, IsActive: true}
	return id
}

func (r *rig) event(kind, trigger string, data map[string]any) events.IntegrationEvent {
	d := map[string]any{"workspace_id": r.ws.ID()}
	for k, v := range data {
		d[k] = v
	}
	return events.IntegrationEvent{ID: uuid.NewString(), Type: kind, Subject: trigger, Data: d}
}

func (r *rig) set(id string, change func(*domain.Trigger)) {
	t := r.triggers[id]
	change(&t)
	r.triggers[id] = t
}

func (r *rig) handle(e events.IntegrationEvent) error { return r.handleIn(context.Background(), e) }

func (r *rig) handleIn(ctx context.Context, e events.IntegrationEvent) error {
	h := notify.TriggerFailures{Triggers: r, Graph: r, Agents: r, Slugs: r, Mail: r, Sent: r,
		AppURL: "https://app.example.test/", Log: slog.New(slog.DiscardHandler)}
	return h.Handle(ctx, e)
}

func (r *rig) must(t *testing.T, e events.IntegrationEvent) {
	t.Helper()
	if err := r.handle(e); err != nil {
		t.Fatal(err)
	}
}

func TestATriggerThatStartsFailingIsMailedToWhoSetItUp(t *testing.T) {
	r := newRig(t)
	r.must(t, r.event(events.TriggerFailing, r.trigger("Daily report", "alice"),
		map[string]any{"error": "Notion answered 401:\n <token> expired", "task_id": "t1"}))
	if len(r.mail) != 1 || r.mail[0].to != "alice" {
		t.Fatalf("%+v", r.mail)
	}
	m := r.mail[0].mail
	if m.Subject != "“Daily report” failed" {
		t.Fatalf("subject %q", m.Subject)
	}
	if want := "Support bot could not finish “Daily report”.\n\nNotion answered 401: <token> expired\n\n" +
		"Open the task: https://app.example.test/w/acme/tasks/t1"; m.Text != want {
		t.Fatalf("text %q", m.Text)
	}
	if strings.Contains(m.HTML, "<token>") || !strings.Contains(m.HTML, "&lt;token&gt; expired") {
		t.Fatalf("html %q", m.HTML)
	}
}

func TestAFailureThatStartedNoTaskLinksTheTrigger(t *testing.T) {
	r := newRig(t)
	id := r.trigger("Daily report", "alice")
	r.must(t, r.event(events.TriggerFailing, id, map[string]any{"task_id": ""}))
	if text := r.mail[0].mail.Text; !strings.HasSuffix(text, "/w/acme/triggers/"+id) || !strings.Contains(text, "No reason was recorded.") {
		t.Fatal(text)
	}
}

func TestAnAgentIsMailedAboutOnceADayHoweverManyTriggersFail(t *testing.T) {
	r := newRig(t)
	for _, name := range []string{"a", "b", "a"} {
		r.must(t, r.event(events.TriggerFailing, r.trigger(name, "alice"), nil))
	}
	if len(r.mail) != 1 {
		t.Fatalf("mailed %d times", len(r.mail))
	}
}

func TestATriggerSwitchedOffIsMailedEvenInsideTheWindow(t *testing.T) {
	r := newRig(t)
	id := r.trigger("Daily report", "alice")
	r.must(t, r.event(events.TriggerFailing, id, nil))
	r.set(id, func(t *domain.Trigger) { t.IsActive = false })
	off := r.event(events.TriggerAutoDisabled, id, map[string]any{"consecutive_failures": float64(5), "error": "boom", "task_id": "t1"})
	r.must(t, off)
	r.must(t, off)
	if len(r.mail) != 2 {
		t.Fatalf("mailed %d times", len(r.mail))
	}
	m := r.mail[1].mail
	if m.Subject != "“Daily report” is switched off" || !strings.Contains(m.Text, "5 times in a row") ||
		!strings.HasSuffix(m.Text, "/w/acme/triggers/"+id) {
		t.Fatalf("%+v", m)
	}
}

func TestATriggerKeptForAMemberWhoLeftIsMailedToWhoKeptIt(t *testing.T) {
	r := newRig(t)
	id := r.trigger("Daily report", "gone")
	by := "alice"
	r.set(id, func(t *domain.Trigger) { t.KeptBy = &by })
	r.must(t, r.event(events.TriggerFailing, id, nil))
	if len(r.mail) != 1 || r.mail[0].to != "alice" {
		t.Fatalf("%+v", r.mail)
	}
}

func TestNobodyIsMailedAboutWhatTheyMayNotRead(t *testing.T) {
	r := newRig(t)
	r.must(t, r.event(events.TriggerFailing, r.trigger("x", "bob"), nil))
	r.must(t, r.event(events.TriggerFailing, uuid.NewString(), nil))
	r.must(t, r.event("trigger.created", r.trigger("x", "alice"), nil))
	secret := r.trigger("x", "alice")
	r.hidden = map[string]bool{secret: true}
	r.must(t, r.event(events.TriggerFailing, secret, nil))
	if len(r.mail) != 0 {
		t.Fatalf("%+v", r.mail)
	}
	r.down = errors.New("graph unreachable")
	if err := r.handle(r.event(events.TriggerFailing, r.trigger("x", "alice"), nil)); !errors.Is(err, r.down) || len(r.mail) != 0 {
		t.Fatalf("an unreachable graph was taken for an answer: %v", err)
	}
}

func TestAMailThatWasNotSentIsSentOnRedelivery(t *testing.T) {
	r := newRig(t)
	e := r.event(events.TriggerFailing, r.trigger("x", "alice"), nil)
	r.refuse = errors.New("connection refused")
	if err := r.handle(e); !errors.Is(err, r.refuse) {
		t.Fatalf("a failed send was acknowledged: %v", err)
	}
	r.refuse = nil
	r.must(t, e)
	if len(r.mail) != 1 {
		t.Fatalf("mailed %d times", len(r.mail))
	}
}

func TestSomeoneWithoutAnEmailIsNotRetried(t *testing.T) {
	r := newRig(t)
	r.refuse = identityapi.ErrNoAddress
	r.must(t, r.event(events.TriggerFailing, r.trigger("x", "alice"), nil))
}

func TestAMailCutOffByAShutdownIsSentOnRedelivery(t *testing.T) {
	r := newRig(t)
	e := r.event(events.TriggerFailing, r.trigger("x", "alice"), nil)
	ctx, stop := context.WithCancel(context.Background())
	r.sending, r.refuse = stop, context.Canceled
	if err := r.handleIn(ctx, e); err == nil {
		t.Fatal("a send cut off was acknowledged")
	}
	r.sending, r.refuse = nil, nil
	r.must(t, e)
	if len(r.mail) != 1 {
		t.Fatalf("mailed %d times", len(r.mail))
	}
}

func TestWhatWasFixedMeanwhileIsNotMailed(t *testing.T) {
	r := newRig(t)
	recovered, back := r.trigger("a", "alice"), r.trigger("b", "alice")
	r.set(recovered, func(t *domain.Trigger) { t.Consecutive = 0 })
	r.must(t, r.event(events.TriggerFailing, recovered, nil))
	r.must(t, r.event(events.TriggerAutoDisabled, back, nil))
	if len(r.mail) != 0 {
		t.Fatalf("%+v", r.mail)
	}
}

func TestARunByHandIsMailedOnlyToSomeoneElse(t *testing.T) {
	r := newRig(t)
	id := r.trigger("x", "alice")
	r.must(t, r.event(events.TriggerFailing, id, map[string]any{"fired_by": "alice"}))
	if len(r.mail) != 0 {
		t.Fatal("mailed whoever pressed run")
	}
	r.must(t, r.event(events.TriggerFailing, id, map[string]any{"fired_by": "bob"}))
	if len(r.mail) != 1 {
		t.Fatalf("mailed %d times", len(r.mail))
	}
}

func TestAnEventFromBeforeItNamedItsWorkspaceIsSkipped(t *testing.T) {
	r := newRig(t)
	r.must(t, events.IntegrationEvent{Type: events.TriggerAutoDisabled, Subject: r.trigger("x", "alice")})
	if len(r.mail) != 0 {
		t.Fatalf("%+v", r.mail)
	}
}
