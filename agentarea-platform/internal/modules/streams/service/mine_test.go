package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	catalogapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/catalog/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/service"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/store"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/store/storetest"
)

// oneSourceType is a catalog of one entry whose summary is the body's title.
type oneSourceType struct{ catalogapi.SourceTypes }

func (oneSourceType) SourceTypeRowsBySlug(_ context.Context, slug string) ([]catalogapi.SourceTypeRow, error) {
	if slug != "hook" {
		return nil, nil
	}
	return []catalogapi.SourceTypeRow{{Slug: slug, Spec: json.RawMessage(`{"slug":"hook","name":"Hook","delivery":"webhook","event":{"kind":"k","summary":"{body:title}"}}`)}}, nil
}

// mineDB counts the sessions open and holds back the reads of the workspace Slow until they are given up.
type mineDB struct {
	storetest.DB
	open *int32Gauge
	slow string
}

type int32Gauge struct{ ch chan int }

func newGauge() *int32Gauge { g := &int32Gauge{ch: make(chan int, 1)}; g.ch <- 0; return g }
func (g *int32Gauge) add(n int) int {
	v := <-g.ch + n
	g.ch <- v
	return v
}

func (d mineDB) Read(ctx context.Context, ws scope.Workspace) (db.Session, func(), error) {
	if ws.ID() == d.slow {
		<-ctx.Done()
		return db.Session{}, nil, ctx.Err()
	}
	s, release, err := d.DB.Read(ctx, ws)
	d.open.add(1)
	return s, func() { d.open.add(-1); release() }, err
}

// mineGraph fails when it is unreachable, and when it is asked while a session is open.
type mineGraph struct {
	*storetest.Graph
	t     *testing.T
	open  *int32Gauge
	down  error
	alone bool
}

func (g *mineGraph) BatchCheck(ctx context.Context, items []authz.CheckItem) ([]bool, error) {
	if g.down != nil {
		return nil, g.down
	}
	if g.alone && g.open.add(0) != 0 {
		g.t.Error("the graph was asked while a session was open")
	}
	return g.Graph.BatchCheck(ctx, items)
}

type mineRig struct {
	t     *testing.T
	db    *mineDB
	graph *mineGraph
	names map[string]scope.Workspace
	p     authn.Principal
}

func newMineRig(t *testing.T, workspaces int) (*mineRig, []scope.Workspace) {
	t.Helper()
	pool, open := storetest.Pool(t), newGauge()
	r := &mineRig{t: t, db: &mineDB{DB: storetest.DB{Pool: pool}, open: open}, names: map[string]scope.Workspace{}, p: authn.Principal{UserID: "u1"},
		graph: &mineGraph{Graph: &storetest.Graph{}, t: t, open: open, alone: workspaces == 1}}
	var out []scope.Workspace
	for range workspaces {
		ws := storetest.Workspace(t, pool)
		out = append(out, ws)
		r.names[ws.ID()], r.names[ws.Slug()] = ws, ws
		r.p.AccessibleWorkspaces = append(r.p.AccessibleWorkspaces, ws.ID())
	}
	return r, out
}

func (r *mineRig) svc() *service.Service {
	return service.New(service.Deps{Archives: storetest.Archives{}, DB: *r.db, Graph: r.graph, SourceTypes: oneSourceType{}, MineTimeout: 2 * time.Second})
}

func (r *mineRig) enter(_ context.Context, p authn.Principal, ref string) (authn.Caller, error) {
	ws, ok := r.names[ref]
	if !ok || !slices.Contains(p.AccessibleWorkspaces, ws.ID()) {
		return authn.Caller{}, &scope.UnreachableError{Reference: ref}
	}
	return p.Enter(ws)
}

// stream makes a stream in ws, readable by u1 when readable.
func (r *mineRig) stream(ws scope.Workspace, name string, readable bool) string {
	r.t.Helper()
	id := uuid.NewString()
	if _, err := (store.Streams{}).InsertStream(context.Background(), db.NewSession(ws, r.db.Pool), domain.Stream{ID: id, Name: name, Kind: domain.StreamCustom, CreatedBy: "u1"}, time.Now()); err != nil {
		r.t.Fatal(err)
	}
	if readable {
		r.graph.Grant("User:u1", "can_read", id)
	}
	return id
}

func (r *mineRig) event(ws scope.Workspace, stream, kind, session string, ago time.Duration, body map[string]any) {
	r.t.Helper()
	at := time.Now().UTC().Add(-ago)
	hook := "hook"
	e := domain.Event{ID: uuid.NewString(), Kind: kind, Source: "test", OccurredAt: at, Data: map[string]any{"body": body}, StreamID: stream,
		WorkspaceID: ws.ID(), CreatedBy: "u1", EventKey: uuid.NewString(), ReceivedAt: at, SourceType: &hook}
	if session != "" {
		e.SessionKey = &session
	}
	if ok, err := (store.Streams{}).RecordEvent(context.Background(), db.NewSession(ws, r.db.Pool), e); err != nil || !ok {
		r.t.Fatalf("record = %v, %v", ok, err)
	}
}

func titles(evs []service.MineEvent) []string {
	var out []string
	for _, e := range evs {
		if e.Line.Title != nil {
			out = append(out, *e.Line.Title)
		}
	}
	return out
}

func TestMyEventsMergesWorkspacesAndPagesThroughThem(t *testing.T) {
	r, ws := newMineRig(t, 2)
	a, b, secret := r.stream(ws[0], "a", true), r.stream(ws[1], "b", true), r.stream(ws[1], "secret", false)
	for i, title := range []string{"1", "2", "3", "4", "5"} {
		on, st := ws[i%2], []string{a, b}[i%2]
		r.event(on, st, "k", "", 0, map[string]any{"title": title})
	}
	r.event(ws[1], secret, "k", "", 0, map[string]any{"title": "not theirs"})

	var got []string
	var before *int64
	for pages := 0; ; pages++ {
		page, err := r.svc().MyEvents(context.Background(), r.p, r.enter, "", domain.FeedFilter{Platform: true}, before, 2)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, titles(page.Events)...)
		if len(page.Missing) != 0 {
			t.Fatalf("missing %v", page.Missing)
		}
		if before = page.NextBefore; before == nil {
			if pages != 2 {
				t.Fatalf("%d pages", pages+1)
			}
			break
		}
	}
	if want := []string{"5", "4", "3", "2", "1"}; !slices.Equal(got, want) {
		t.Fatalf("events %v, want %v", got, want)
	}
	if r.graph.Listed != 0 {
		t.Fatal("the graph was enumerated")
	}

	one, err := r.svc().MyEvents(context.Background(), r.p, r.enter, ws[1].Slug(), domain.FeedFilter{Platform: true}, nil, 50)
	if err != nil || !slices.Equal(titles(one.Events), []string{"4", "2"}) || one.Events[0].Stream.Name != "b" || one.Events[0].Workspace.Slug() != ws[1].Slug() {
		t.Fatalf("one workspace: %v %+v", err, one)
	}
	_, err = r.svc().MyEvents(context.Background(), r.p, r.enter, "elsewhere", domain.FeedFilter{}, nil, 50)
	var he *httpx.Error
	if !errors.As(err, &he) || he.Status != http.StatusForbidden {
		t.Fatalf("a foreign workspace: %v", err)
	}
}

func TestMyAlertsGroupsWhatIsOpen(t *testing.T) {
	r, ws := newMineRig(t, 1)
	al, chat, secret := r.stream(ws[0], "alerts", true), r.stream(ws[0], "chat", true), r.stream(ws[0], "secret", false)
	alert := func(name string) map[string]any {
		return map[string]any{"commonLabels": map[string]any{"alertname": name}}
	}
	r.event(ws[0], al, "alert.firing", "old", 7*time.Hour, alert("Aged out"))
	r.event(ws[0], al, "alert.firing", "disk", 5*time.Hour, alert("Before it was resolved"))
	r.event(ws[0], al, "alert.resolved", "disk", 4*time.Hour, alert("Disk"))
	r.event(ws[0], al, "alert.firing", "disk", 3*time.Hour, alert("Disk"))
	r.event(ws[0], al, "alert.firing", "disk", 2*time.Hour, alert("Disk"))
	r.event(ws[0], al, "alert.firing", "queue", 90*time.Minute, alert("Queue"))
	r.event(ws[0], al, "alert.resolved", "queue", 80*time.Minute, alert("Queue"))
	r.event(ws[0], al, "alert.firing", "", time.Hour, alert("No key"))
	r.event(ws[0], chat, "message", "c1", 30*time.Minute, map[string]any{"title": "Hello"})
	r.event(ws[0], secret, "alert.firing", "s", 0, alert("Not theirs"))
	since := time.Now().Add(-6 * time.Hour)

	read := func(watched []string, limit int) service.MineAlerts {
		t.Helper()
		out, err := r.svc().MyAlerts(context.Background(), r.p, r.enter, "", watched, since, limit)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	names := func(l service.MineAlerts) (out []string) {
		for _, a := range l.Alerts {
			out = append(out, *a.Line.Title)
		}
		return out
	}
	got := read(nil, 10)
	if !slices.Equal(names(got), []string{"No key", "Disk"}) || got.Truncated {
		t.Fatalf("open: %v %v", names(got), got.Truncated)
	}
	disk := got.Alerts[1]
	if disk.Times != 2 || disk.ResolvedSequence == 0 || disk.ResolvedSequence >= disk.Sequence || time.Since(disk.FirstAt).Round(time.Hour) != 3*time.Hour ||
		time.Since(disk.ReceivedAt).Round(time.Hour) != 2*time.Hour {
		t.Fatalf("disk: %+v", disk)
	}
	if got := read([]string{chat, secret}, 10); !slices.Equal(names(got), []string{"Hello", "No key", "Disk"}) {
		t.Fatalf("watching the chat: %v", names(got))
	}
	if got := read(nil, 1); !slices.Equal(names(got), []string{"No key"}) || !got.Truncated {
		t.Fatalf("limited: %v %v", names(got), got.Truncated)
	}
}

func TestAWorkspaceThatCannotBeReadIsNamedAndTheOthersAreRead(t *testing.T) {
	r, ws := newMineRig(t, 3)
	for _, w := range ws {
		r.event(w, r.stream(w, "s", true), "alert.firing", "k", 0, map[string]any{"title": w.Slug()})
	}
	folder := uuid.NewString()
	r.p.FolderWorkspaces = []string{folder}
	r.db.slow = ws[0].ID()
	delete(r.names, ws[1].ID())
	want := []service.Missing{{WorkspaceID: ws[0].ID(), Reason: service.MissingUnavailable}, {WorkspaceID: ws[1].ID(), Reason: service.MissingNoAccess},
		{WorkspaceID: folder, Reason: service.MissingNoAccess}}

	page, err := r.svc().MyEvents(context.Background(), r.p, r.enter, "", domain.FeedFilter{}, nil, 50)
	if err != nil || !slices.Equal(titles(page.Events), []string{ws[2].Slug()}) || !slices.Equal(page.Missing, want) {
		t.Fatalf("events: %v %v missing %v", err, titles(page.Events), page.Missing)
	}
	alerts, err := r.svc().MyAlerts(context.Background(), r.p, r.enter, "", nil, time.Now().Add(-time.Hour), 50)
	if err != nil || len(alerts.Alerts) != 1 || !slices.Equal(alerts.Missing, want) {
		t.Fatalf("alerts: %v %+v", err, alerts)
	}

	r.p.AccessibleWorkspaces = []string{ws[0].ID()}
	if _, err := r.svc().MyEvents(context.Background(), r.p, r.enter, "", domain.FeedFilter{}, nil, 50); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("none could be read: %v", err)
	}
}

func TestAnUnreachableGraphFailsTheWholeRead(t *testing.T) {
	r, ws := newMineRig(t, 2)
	r.event(ws[0], r.stream(ws[0], "s", true), "alert.firing", "k", 0, nil)
	r.graph.down = errors.New("graph is down")
	if _, err := r.svc().MyEvents(context.Background(), r.p, r.enter, "", domain.FeedFilter{}, nil, 50); !errors.Is(err, r.graph.down) {
		t.Fatalf("events: %v", err)
	}
	if _, err := r.svc().MyAlerts(context.Background(), r.p, r.enter, "", nil, time.Now(), 50); !errors.Is(err, r.graph.down) {
		t.Fatalf("alerts: %v", err)
	}
}

func TestTheSourceOfAStreamTheyDoNotReadSaysNothing(t *testing.T) {
	r, ws := newMineRig(t, 1)
	out, secret := r.stream(ws[0], "out", true), r.stream(ws[0], "secret", false)
	hook, now := "hook", time.Now().UTC()
	// An event forwarded to another stream keeps the source it came by.
	for _, st := range []string{out, secret} {
		cred := uuid.NewString()
		src, err := (store.Streams{}).InsertSource(context.Background(), db.NewSession(ws[0], r.db.Pool), domain.Source{ID: uuid.NewString(), StreamID: st, Kind: domain.SourcePoll,
			SourceType: &hook, CredentialKey: &cred, WebhookConfig: map[string]any{"url": "https://" + st + ".example/feed"}, CreatedBy: "u1"}, now)
		if err != nil {
			t.Fatal(err)
		}
		e := domain.Event{ID: uuid.NewString(), Kind: "k", Source: "test", OccurredAt: now, Data: map[string]any{"body": map[string]any{"title": st}}, StreamID: out,
			WorkspaceID: ws[0].ID(), CreatedBy: "u1", EventKey: uuid.NewString(), ReceivedAt: now, SourceType: &hook, SourceID: &src.ID}
		if ok, err := (store.Streams{}).RecordEvent(context.Background(), db.NewSession(ws[0], r.db.Pool), e); err != nil || !ok {
			t.Fatalf("record = %v, %v", ok, err)
		}
	}
	page, err := r.svc().MyEvents(context.Background(), r.p, r.enter, "", domain.FeedFilter{}, nil, 50)
	if err != nil || len(page.Events) != 2 {
		t.Fatalf("%v %+v", err, page)
	}
	if theirs, own := page.Events[0].SourceHost, page.Events[1].SourceHost; theirs != "" || own != out+".example" {
		t.Fatalf("hosts: %q of the secret stream, %q of their own", theirs, own)
	}
	if page.Events[0].Data != nil {
		t.Fatal("a row holds its body")
	}
}

func TestABusyWorkspaceDoesNotPushOutTheAlertsOfAnother(t *testing.T) {
	r, ws := newMineRig(t, 2)
	quiet, busy := r.stream(ws[0], "quiet", true), r.stream(ws[1], "busy", true)
	r.event(ws[0], quiet, "alert.firing", "one", time.Hour, map[string]any{"title": "quiet"})
	for range 3 {
		r.event(ws[1], busy, "alert.firing", "", 0, map[string]any{"title": "busy"})
	}
	got, err := r.svc().MyAlerts(context.Background(), r.p, r.enter, "", nil, time.Now().Add(-2*time.Hour), 2)
	if err != nil || !got.Truncated || len(got.Alerts) != 3 || *got.Alerts[2].Line.Title != "quiet" {
		t.Fatalf("%v %+v", err, got)
	}
}
