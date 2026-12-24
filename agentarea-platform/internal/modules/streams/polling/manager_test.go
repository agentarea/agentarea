package polling

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	metricnoop "go.opentelemetry.io/otel/metric/noop"
	tracenoop "go.opentelemetry.io/otel/trace/noop"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
)

type fakeSources struct {
	mu         sync.Mutex
	list       []Source
	polled     map[string]string
	failed     map[string]string
	registered map[string]string
	// unregistered are the sources whose registered URL was cleared.
	unregistered []string
	subscribed   []subscribed
	retryIn      map[string]time.Duration
	pollErr      error
}

type subscribed struct {
	id, url, subscriptionID, cursor string
	refreshBefore                   *time.Time
}

func newFakeSources(list ...Source) *fakeSources {
	return &fakeSources{
		list: list, polled: map[string]string{}, failed: map[string]string{}, registered: map[string]string{},
		retryIn: map[string]time.Duration{},
	}
}

func (f *fakeSources) Load(context.Context) ([]Source, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Source(nil), f.list...), nil
}

func (f *fakeSources) Polled(_ context.Context, id, cursor string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.pollErr != nil {
		return f.pollErr
	}
	f.polled[id] = cursor
	return nil
}

func (f *fakeSources) Failed(_ context.Context, id, reason string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failed[id] = reason
	return nil
}

func (f *fakeSources) SubscribeFailed(_ context.Context, id, reason string, retryIn time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failed[id] = reason
	f.retryIn[id] = retryIn
	return nil
}

func (f *fakeSources) Subscribed(_ context.Context, id, url, subscriptionID string, refreshBefore *time.Time, cursor string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.registered[id] = url
	f.subscribed = append(f.subscribed, subscribed{id: id, url: url, subscriptionID: subscriptionID, refreshBefore: refreshBefore, cursor: cursor})
	return nil
}

func (f *fakeSources) Registered(_ context.Context, id, url string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.registered[id] = url
	return nil
}

func (f *fakeSources) Unregistered(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.unregistered = append(f.unregistered, id)
	for i := range f.list {
		if f.list[i].ID == id {
			f.list[i].RegisteredURL = ""
		}
	}
	return nil
}

type published struct {
	sourceID string
	gap      string
	item     any
}

type fakePublisher struct {
	mu       sync.Mutex
	got      []published
	failAt   int
	failWith error
	calls    int
}

func (f *fakePublisher) IngestPolled(_ context.Context, id string, raw json.RawMessage, _ time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.failAt > 0 && f.calls == f.failAt {
		if f.failWith != nil {
			return f.failWith
		}
		return errors.New("bus down")
	}
	var item any
	if err := json.Unmarshal(raw, &item); err != nil {
		return err
	}
	f.got = append(f.got, published{sourceID: id, item: item})
	return nil
}

func (f *fakePublisher) IngestGap(_ context.Context, id, reason, _ string, _ time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.got = append(f.got, published{sourceID: id, gap: reason})
	return nil
}

type call struct {
	url    string
	values Values
}

type fakeCaller struct {
	mu    sync.Mutex
	calls []call
	err   error
}

func (f *fakeCaller) Call(_ context.Context, req Request, v Values) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call{url: req.URL, values: v})
	return nil, f.err
}

type fakeClaimer struct{}

func (fakeClaimer) TryClaim(context.Context, string) (bool, error) { return true, nil }
func (fakeClaimer) Renew(context.Context, string) error            { return nil }
func (fakeClaimer) Release(context.Context, string) error          { return nil }

func noCredentials(context.Context, scope.Workspace, string, string, string) (map[string]string, error) {
	return map[string]string{}, nil
}

func webhookURL(id string) string { return "https://api.example.com/webhooks/" + id }

type fixedTransport struct {
	result    Result
	err       error
	seen      []string
	instances []string
}

func (f *fixedTransport) Fetch(_ context.Context, fetch Fetch) (Result, error) {
	f.seen = append(f.seen, fetch.Values.Cursor)
	f.instances = append(f.instances, fetch.MCPInstanceID)
	return f.result, f.err
}

func newManager(src *fakeSources, pub *fakePublisher, caller *fakeCaller, tr Transport) *Manager {
	m, err := NewManager(Deps{
		Sources:     src,
		Credentials: noCredentials,
		Transports:  Transports{"fixed": tr},
		Intake:      pub,
		Caller:      caller,
		Claimer:     fakeClaimer{},
		WebhookURL:  webhookURL,
		Interval:    time.Hour,
		MaxPollers:  10,
		Meter:       metricnoop.NewMeterProvider().Meter("test"),
		Tracer:      tracenoop.NewTracerProvider().Tracer("test"),
	})
	if err != nil {
		panic(err)
	}
	return m
}

func pollSource() Source {
	return Source{
		ID: "src-1", WorkspaceID: "11111111-1111-1111-1111-111111111111", Kind: KindPoll, Slug: "feedy", Cursor: "c0",
		Entry: Entry{Slug: "feedy", Poll: &Poll{Transport: "fixed", Interval: "1h"}},
	}
}

func TestAPollPublishesTheGapThenItemsInOrderThenStoresTheCursor(t *testing.T) {
	src := newFakeSources()
	pub := &fakePublisher{}
	tr := &fixedTransport{result: Result{Items: []any{"a", "b"}, Cursor: "c2", Gap: "renumbered"}}
	m := newManager(src, pub, &fakeCaller{}, tr)

	next, _, err := m.pollOnce(context.Background(), pollSource(), tr, "c0")
	if err != nil {
		t.Fatalf("pollOnce: %v", err)
	}
	if next != "c2" || src.polled["src-1"] != "c2" || tr.seen[0] != "c0" {
		t.Fatalf("next = %q, stored = %q, asked with %v", next, src.polled["src-1"], tr.seen)
	}
	if len(pub.got) != 3 || pub.got[0].gap != "renumbered" || pub.got[1].item != "a" || pub.got[2].item != "b" {
		t.Fatalf("published = %+v", pub.got)
	}
}

func TestAFailedPublishDoesNotMoveTheCursor(t *testing.T) {
	src := newFakeSources()
	pub := &fakePublisher{failAt: 2}
	tr := &fixedTransport{result: Result{Items: []any{"a", "b"}, Cursor: "c2"}}
	m := newManager(src, pub, &fakeCaller{}, tr)

	next, _, err := m.pollOnce(context.Background(), pollSource(), tr, "c0")
	if err == nil {
		t.Fatal("a failed publish reported success")
	}
	if next != "c0" {
		t.Fatalf("cursor moved to %q", next)
	}
	if _, stored := src.polled["src-1"]; stored {
		t.Fatal("the cursor was stored after a failed publish")
	}
}

func TestAnItemNoRetryCanIngestDoesNotHoldTheCursor(t *testing.T) {
	src := newFakeSources()
	pub := &fakePublisher{failAt: 1, failWith: fmt.Errorf("%w: not an object", ErrUnprocessable)}
	tr := &fixedTransport{result: Result{Items: []any{"bad", "b"}, Cursor: "c2"}}
	m := newManager(src, pub, &fakeCaller{}, tr)

	next, _, err := m.pollOnce(context.Background(), pollSource(), tr, "c0")
	if err != nil || next != "c2" || src.polled["src-1"] != "c2" {
		t.Fatalf("next = %q, stored = %q, err = %v", next, src.polled["src-1"], err)
	}
	if len(pub.got) != 1 || pub.got[0].item != "b" {
		t.Fatalf("ingested = %+v", pub.got)
	}
}

func TestNothingNewKeepsTheStoredCursor(t *testing.T) {
	src := newFakeSources()
	tr := &fixedTransport{}
	m := newManager(src, &fakePublisher{}, &fakeCaller{}, tr)

	next, _, err := m.pollOnce(context.Background(), pollSource(), tr, "c0")
	if err != nil || next != "c0" {
		t.Fatalf("next = %q, err = %v", next, err)
	}
	if cursor, ok := src.polled["src-1"]; !ok || cursor != "" {
		t.Fatalf("stored = %q, %v; want the poll recorded with the cursor kept", cursor, ok)
	}
}

func TestAPollErrorIsRecordedOnTheSource(t *testing.T) {
	src := newFakeSources(pollSource())
	tr := &fixedTransport{err: errors.New("HTTP 502")}
	m := newManager(src, &fakePublisher{}, &fakeCaller{}, tr)

	ctx, cancel := context.WithCancel(context.Background())
	m.reconcile(ctx)
	deadline := time.Now().Add(5 * time.Second)
	for {
		src.mu.Lock()
		reason := src.failed["src-1"]
		src.mu.Unlock()
		if reason == "HTTP 502" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("failure not recorded: %v", src.failed)
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
}

func webhookSource(registeredURL string) Source {
	return Source{
		ID: "src-w", WorkspaceID: "11111111-1111-1111-1111-111111111111", Kind: KindWebhook, Slug: "chat", WebhookID: "w1",
		RegisteredURL: registeredURL,
		Entry: Entry{Slug: "chat", Registration: &Registration{
			Register:   &Request{Method: "POST", URL: "https://chat.example/set"},
			Unregister: &Request{Method: "POST", URL: "https://chat.example/delete"},
		}},
	}
}

func TestAWebhookSourceIsRegisteredWithItsURL(t *testing.T) {
	src := newFakeSources(webhookSource(""))
	caller := &fakeCaller{}
	m := newManager(src, &fakePublisher{}, caller, &fixedTransport{})

	m.reconcile(context.Background())
	if len(caller.calls) != 1 || caller.calls[0].url != "https://chat.example/set" ||
		caller.calls[0].values.WebhookURL != "https://api.example.com/webhooks/w1" {
		t.Fatalf("calls = %+v", caller.calls)
	}
	if src.registered["src-w"] != "https://api.example.com/webhooks/w1" {
		t.Fatalf("registered = %v", src.registered)
	}
}

func TestARegisteredSourceIsNotRegisteredAgain(t *testing.T) {
	src := newFakeSources(webhookSource("https://api.example.com/webhooks/w1"))
	caller := &fakeCaller{}
	m := newManager(src, &fakePublisher{}, caller, &fixedTransport{})

	m.reconcile(context.Background())
	if len(caller.calls) != 0 {
		t.Fatalf("calls = %+v", caller.calls)
	}
}

func TestAFailedRegistrationIsRecordedAndRetried(t *testing.T) {
	src := newFakeSources(webhookSource(""))
	caller := &fakeCaller{err: errors.New("HTTP 401")}
	m := newManager(src, &fakePublisher{}, caller, &fixedTransport{})

	m.reconcile(context.Background())
	m.reconcile(context.Background())
	if len(caller.calls) != 2 || src.failed["src-w"] != "registration: HTTP 401" || src.registered["src-w"] != "" {
		t.Fatalf("calls = %d, failed = %v, registered = %v", len(caller.calls), src.failed, src.registered)
	}
}

func TestADeletedSourceIsUnregistered(t *testing.T) {
	src := newFakeSources(webhookSource(""))
	caller := &fakeCaller{}
	m := newManager(src, &fakePublisher{}, caller, &fixedTransport{})

	m.reconcile(context.Background())
	src.mu.Lock()
	src.list = nil
	src.mu.Unlock()
	m.reconcile(context.Background())

	if len(caller.calls) != 2 || caller.calls[1].url != "https://chat.example/delete" {
		t.Fatalf("calls = %+v", caller.calls)
	}
	m.reconcile(context.Background())
	if len(caller.calls) != 2 {
		t.Fatalf("unregistered twice: %+v", caller.calls)
	}
	if len(src.unregistered) != 1 || src.unregistered[0] != "src-w" {
		t.Fatalf("the registered URL was not cleared: %v", src.unregistered)
	}
}

func TestASourceWhoseTypeIsMissingKeepsItsWebhook(t *testing.T) {
	src := newFakeSources(webhookSource(""))
	caller := &fakeCaller{}
	m := newManager(src, &fakePublisher{}, caller, &fixedTransport{})
	ctx := context.Background()

	m.reconcile(ctx)
	registered := src.registered["src-w"]
	src.mu.Lock()
	src.list = []Source{{ID: "src-w", Kind: KindWebhook, Slug: "chat", Held: true}}
	src.mu.Unlock()
	m.reconcile(ctx)
	m.reconcile(ctx)
	if len(caller.calls) != 1 || len(src.unregistered) != 0 {
		t.Fatalf("a source whose type is missing was taken for deleted: calls = %+v, unregistered = %v", caller.calls, src.unregistered)
	}

	src.mu.Lock()
	src.list = []Source{webhookSource(registered)}
	src.mu.Unlock()
	m.reconcile(ctx)
	if len(caller.calls) != 1 {
		t.Fatalf("registered again though the provider still has it: %+v", caller.calls)
	}

	src.mu.Lock()
	src.list = nil
	src.mu.Unlock()
	m.reconcile(ctx)
	if len(caller.calls) != 2 || caller.calls[1].url != "https://chat.example/delete" {
		t.Fatalf("the deleted source was not unregistered: %+v", caller.calls)
	}
}

func TestAHeldPollSourceIsNotPolled(t *testing.T) {
	src := newFakeSources(Source{ID: "src-1", Kind: KindPoll, Slug: "gone", Held: true})
	m := newManager(src, &fakePublisher{}, &fakeCaller{}, &fixedTransport{})

	m.reconcile(context.Background())
	m.mu.Lock()
	pollers := len(m.pollers)
	m.mu.Unlock()
	time.Sleep(50 * time.Millisecond)
	src.mu.Lock()
	defer src.mu.Unlock()
	if pollers != 0 || len(src.failed) != 0 {
		t.Fatalf("pollers = %d, failed = %v", pollers, src.failed)
	}
}

func TestAPollerThatClearsTheWebhookForgetsItsURL(t *testing.T) {
	src := webhookSource("https://api.example.com/webhooks/w1")
	src.Kind = KindPoll
	fake := newFakeSources(src)
	caller := &fakeCaller{}
	m := newManager(fake, &fakePublisher{}, caller, &fixedTransport{})

	m.clearWebhook(context.Background(), src)
	if len(caller.calls) != 1 || caller.calls[0].url != "https://chat.example/delete" {
		t.Fatalf("calls = %+v", caller.calls)
	}
	if len(fake.unregistered) != 1 || fake.unregistered[0] != "src-w" {
		t.Fatalf("the registered URL was not cleared: %v", fake.unregistered)
	}

	failing := newFakeSources(src)
	m = newManager(failing, &fakePublisher{}, &fakeCaller{err: errors.New("HTTP 500")}, &fixedTransport{})
	m.clearWebhook(context.Background(), src)
	if len(failing.unregistered) != 0 {
		t.Fatalf("cleared after a failed unregister: %v", failing.unregistered)
	}
}
