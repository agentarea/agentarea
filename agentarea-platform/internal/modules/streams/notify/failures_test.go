package notify_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/events"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	identityapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/api"
	runsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/notify"
)

type tasks map[string]runsapi.OutcomeTask

func (t tasks) OutcomeTask(_ context.Context, _ scope.Workspace, id string) (runsapi.OutcomeTask, bool, error) {
	task, ok := t[id]
	return task, ok, nil
}

type graph struct {
	readers map[string]bool
	down    error
}

func (g graph) Check(_ context.Context, subject, relation, objectType, objectID string) (bool, error) {
	if g.down != nil {
		return false, g.down
	}
	return relation == authz.CanRead && objectType == authz.TypeResource && g.readers[subject+"@"+objectID], nil
}

type names map[string]string

func (n names) AgentNames(_ context.Context, _ scope.Workspace, ids []string) (map[string]string, error) {
	out := map[string]string{}
	for _, id := range ids {
		if v, ok := n[id]; ok {
			out[id] = v
		}
	}
	return out, nil
}

type slugs string

func (s slugs) Slug(context.Context, string) (string, error) { return string(s), nil }

type sent struct {
	user string
	mail identityapi.Mail
}

type outbox struct {
	mu   sync.Mutex
	sent []sent
	fail error
}

func (o *outbox) MailUser(_ context.Context, userID string, m identityapi.Mail) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.fail != nil {
		return o.fail
	}
	o.sent = append(o.sent, sent{userID, m})
	return nil
}

// claims is events.Dedup in memory; a claim holds until released.
type claims struct {
	mu   sync.Mutex
	held map[string]time.Duration
}

func (c *claims) Claim(_ context.Context, key string, hold time.Duration) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.held == nil {
		c.held = map[string]time.Duration{}
	}
	if _, ok := c.held[key]; ok {
		return false, nil
	}
	c.held[key] = hold
	return true, nil
}
func (c *claims) Keep(context.Context, string) error { return nil }
func (c *claims) Contains(_ context.Context, key string) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.held[key]
	return ok, nil
}
func (c *claims) Release(_ context.Context, key string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.held, key)
	return nil
}

type fixture struct {
	ws    scope.Workspace
	agent string
	tasks tasks
	graph graph
	box   *outbox
	held  *claims
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	ws, err := scope.NewWorkspace(uuid.NewString(), "acme")
	if err != nil {
		t.Fatal(err)
	}
	agent := uuid.NewString()
	return &fixture{
		ws: ws, agent: agent, tasks: tasks{},
		graph: graph{readers: map[string]bool{authz.UserSubject("alice") + "@" + agent: true}},
		box:   &outbox{}, held: &claims{},
	}
}

func (f *fixture) handler() *notify.TaskFailures {
	return &notify.TaskFailures{
		Tasks: f.tasks, Graph: f.graph, Agents: names{f.agent: "Support bot"}, Slugs: slugs("acme"),
		Mail: f.box, Throttle: f.held, AppURL: "https://app.example.test/",
	}
}

func (f *fixture) task(owner, origin string) string {
	id := uuid.NewString()
	f.tasks[id] = runsapi.OutcomeTask{ID: id, AgentID: f.agent, Owner: owner, OriginType: origin}
	return id
}

func (f *fixture) event(kind, taskID string, data map[string]any) events.IntegrationEvent {
	return events.IntegrationEvent{
		ID: uuid.NewString(), Type: kind, Subject: taskID, Data: data,
		Extensions: map[string]string{"workspace": f.ws.ID()},
	}
}

func TestFailedTaskIsMailedToWhoStartedIt(t *testing.T) {
	f := newFixture(t)
	id := f.task("alice", "")
	err := f.handler().Handle(context.Background(), f.event("task.failed", id, map[string]any{"error": "Notion answered 401: token expired"}))
	if err != nil {
		t.Fatal(err)
	}
	if len(f.box.sent) != 1 || f.box.sent[0].user != "alice" {
		t.Fatalf("%+v", f.box.sent)
	}
	m := f.box.sent[0].mail
	link := "https://app.example.test/w/acme/tasks/" + id
	if !strings.Contains(m.Subject, "Support bot") || !strings.Contains(m.Subject, "acme") {
		t.Fatalf("subject %q", m.Subject)
	}
	for _, body := range []string{m.Text, m.HTML} {
		if !strings.Contains(body, "Notion answered 401: token expired") || !strings.Contains(body, link) {
			t.Fatalf("body %q", body)
		}
	}
}

func TestOnlyFailuresOfTopLevelTasksAreMailed(t *testing.T) {
	f := newFixture(t)
	top, sub := f.task("alice", "trigger"), f.task("alice", "agent")
	for _, e := range []events.IntegrationEvent{
		f.event("task.completed", top, nil),
		f.event("task.cancelled", top, nil),
		f.event("approval.requested", top, nil),
		f.event("task.failed", sub, map[string]any{"error": "boom"}),
		f.event("task.failed", uuid.NewString(), map[string]any{"error": "gone"}),
	} {
		if err := f.handler().Handle(context.Background(), e); err != nil {
			t.Fatalf("%s: %v", e.Type, err)
		}
	}
	if len(f.box.sent) != 0 {
		t.Fatalf("%+v", f.box.sent)
	}
}

func TestOwnerWhoCannotReadTheAgentIsNotMailed(t *testing.T) {
	f := newFixture(t)
	id := f.task("bob", "")
	if err := f.handler().Handle(context.Background(), f.event("task.failed", id, map[string]any{"error": "boom"})); err != nil {
		t.Fatal(err)
	}
	if len(f.box.sent) != 0 {
		t.Fatalf("%+v", f.box.sent)
	}
}

func TestUnreachableGraphIsRetriedNotAllowed(t *testing.T) {
	f := newFixture(t)
	f.graph.down = &authz.UnavailableError{Err: errors.New("dial tcp: refused")}
	id := f.task("alice", "")
	if err := f.handler().Handle(context.Background(), f.event("task.failed", id, map[string]any{"error": "boom"})); err == nil {
		t.Fatal("an unreachable graph was taken for an answer")
	}
	if len(f.box.sent) != 0 {
		t.Fatalf("%+v", f.box.sent)
	}
}

func TestRepeatedFailuresOfOneAgentAreMailedOncePerWindow(t *testing.T) {
	f := newFixture(t)
	h := f.handler()
	for i := 0; i < 3; i++ {
		if err := h.Handle(context.Background(), f.event("task.failed", f.task("alice", ""), map[string]any{"error": "boom"})); err != nil {
			t.Fatal(err)
		}
	}
	if len(f.box.sent) != 1 {
		t.Fatalf("mailed %d times", len(f.box.sent))
	}
	for key, hold := range f.held.held {
		if hold != notify.Window || !strings.Contains(key, f.agent) || !strings.Contains(key, "alice") {
			t.Fatalf("claim %q for %s", key, hold)
		}
	}
}

func TestFailedSendIsRetriedAndNotSwallowedByTheWindow(t *testing.T) {
	f := newFixture(t)
	f.box.fail = errors.New("connection refused")
	id := f.task("alice", "")
	e := f.event("task.failed", id, map[string]any{"failure_reason": "model provider returned 402"})
	if err := f.handler().Handle(context.Background(), e); err == nil {
		t.Fatal("a failed send was acknowledged")
	}
	f.box.fail = nil
	if err := f.handler().Handle(context.Background(), e); err != nil {
		t.Fatal(err)
	}
	if len(f.box.sent) != 1 || !strings.Contains(f.box.sent[0].mail.Text, "model provider returned 402") {
		t.Fatalf("%+v", f.box.sent)
	}
}

func TestOwnerWithoutAnEmailIsSkipped(t *testing.T) {
	f := newFixture(t)
	f.box.fail = identityapi.ErrNoAddress
	if err := f.handler().Handle(context.Background(), f.event("task.failed", f.task("alice", ""), map[string]any{"error": "boom"})); err != nil {
		t.Fatal(err)
	}
}

func TestMailEscapesTheErrorInHTML(t *testing.T) {
	f := newFixture(t)
	if err := f.handler().Handle(context.Background(), f.event("task.failed", f.task("alice", ""), map[string]any{"error": "<script>x</script>"})); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(f.box.sent[0].mail.HTML, "<script>") {
		t.Fatal(f.box.sent[0].mail.HTML)
	}
}
