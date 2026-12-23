package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/domain"
)

const (
	ws1   = "ws-1"
	ws2   = "ws-2"
	admin = "admin-1"
)

type fakeDB struct {
	db.Database
	reads *int
}

func (f fakeDB) Read(_ context.Context, ws scope.Workspace) (db.Session, func(), error) {
	*f.reads++
	return db.NewSession(ws, nil), func() {}, nil
}

func (fakeDB) Write(ctx context.Context, ws scope.Workspace, fn func(context.Context, db.Session) error) error {
	return fn(ctx, db.NewTxSession(ws, nil))
}

func (fakeDB) Global() db.Global { return fakeGlobal{} }

type fakeGlobal struct{}

func (fakeGlobal) Read(context.Context) (db.Querier, func(), error) { return nil, func() {}, nil }

func (fakeGlobal) Write(ctx context.Context, fn func(context.Context, db.Querier) error) error {
	return fn(ctx, nil)
}

type row struct {
	d    domain.Dataplane
	hash string
}

type tokenRow struct {
	t    domain.JoinToken
	hash string
}

type fakeStore struct {
	tokens   []tokenRow
	planes   []row
	settings map[string]domain.Settings
	creds    []domain.RegistryCredential
}

func (f *fakeStore) InsertJoinToken(_ context.Context, s db.Session, t domain.JoinToken, hash string) error {
	t.WorkspaceID = s.Workspace().ID()
	f.tokens = append(f.tokens, tokenRow{t: t, hash: hash})
	return nil
}

func (f *fakeStore) ListJoinTokens(_ context.Context, s db.Session) ([]domain.JoinToken, error) {
	var out []domain.JoinToken
	for _, r := range f.tokens {
		if r.t.WorkspaceID == s.Workspace().ID() {
			out = append(out, r.t)
		}
	}
	return out, nil
}

func (f *fakeStore) RevokeJoinToken(_ context.Context, s db.Session, id string, now time.Time) (bool, error) {
	for i := range f.tokens {
		if f.tokens[i].t.ID == id && f.tokens[i].t.WorkspaceID == s.Workspace().ID() {
			f.tokens[i].t.RevokedAt = &now
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeStore) JoinTokenByHash(_ context.Context, _ db.Querier, hash string) (domain.JoinToken, bool, error) {
	for _, r := range f.tokens {
		if r.hash == hash {
			return r.t, true, nil
		}
	}
	return domain.JoinToken{}, false, nil
}

func (f *fakeStore) UseJoinToken(_ context.Context, s db.Session, id string) (bool, error) {
	for i := range f.tokens {
		t := &f.tokens[i].t
		if t.ID == id && t.WorkspaceID == s.Workspace().ID() && t.RevokedAt == nil && (t.MaxUses == nil || t.Uses < *t.MaxUses) {
			t.Uses++
			return true, nil
		}
	}
	return false, nil
}

func (*fakeStore) LockJoins(context.Context, db.Session) error { return nil }

func (f *fakeStore) LiveDataplanes(_ context.Context, s db.Session, now time.Time) (int, error) {
	n := 0
	for _, r := range f.planes {
		seen := r.d.LastSeenAt != nil && !r.d.LastSeenAt.Before(now.Add(-domain.SeenWithin))
		joined := r.d.LastSeenAt == nil && !r.d.CreatedAt.Before(now.Add(-domain.JoinedWithin))
		if r.d.WorkspaceID == s.Workspace().ID() && r.d.RevokedAt == nil && (seen || joined) {
			n++
		}
	}
	return n, nil
}

func (f *fakeStore) SetLabels(_ context.Context, s db.Session, id string, l map[string]string) (bool, error) {
	for i := range f.planes {
		if f.planes[i].d.ID == id && f.planes[i].d.WorkspaceID == s.Workspace().ID() && f.planes[i].d.RevokedAt == nil {
			f.planes[i].d.Labels = l
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeStore) InsertDataplane(_ context.Context, s db.Session, d domain.Dataplane, keyHash, _ string) error {
	// The column's default: a machine is an MCP host until its hello says otherwise.
	d.WorkspaceID, d.Roles = s.Workspace().ID(), []string{api.RoleMCP}
	f.planes = append(f.planes, row{d: d, hash: keyHash})
	return nil
}

func (f *fakeStore) ListDataplanes(_ context.Context, s db.Session) ([]domain.Dataplane, error) {
	var out []domain.Dataplane
	for _, r := range f.planes {
		if r.d.WorkspaceID == s.Workspace().ID() && r.d.RevokedAt == nil {
			out = append(out, r.d)
		}
	}
	return out, nil
}

func (f *fakeStore) Dataplane(_ context.Context, s db.Session, id string) (domain.Dataplane, bool, error) {
	for _, r := range f.planes {
		if r.d.ID == id && r.d.WorkspaceID == s.Workspace().ID() {
			return r.d, true, nil
		}
	}
	return domain.Dataplane{}, false, nil
}

func (f *fakeStore) LockedDataplane(ctx context.Context, s db.Session, id string) (domain.Dataplane, bool, error) {
	return f.Dataplane(ctx, s, id)
}

func (f *fakeStore) DataplaneByKeyHash(_ context.Context, _ db.Querier, hash string) (domain.Dataplane, bool, error) {
	for _, r := range f.planes {
		if r.hash == hash {
			return r.d, true, nil
		}
	}
	return domain.Dataplane{}, false, nil
}

func (f *fakeStore) RevokeDataplane(_ context.Context, s db.Session, id string, now time.Time) (bool, error) {
	for i := range f.planes {
		if f.planes[i].d.ID == id && f.planes[i].d.WorkspaceID == s.Workspace().ID() {
			f.planes[i].d.RevokedAt = &now
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeStore) Seen(_ context.Context, s db.Session, id string, h domain.Hello, now time.Time) (bool, error) {
	for i := range f.planes {
		if f.planes[i].d.ID == id && f.planes[i].d.WorkspaceID == s.Workspace().ID() && f.planes[i].d.RevokedAt == nil {
			f.planes[i].d.ReportedLabels, f.planes[i].d.LastSeenAt = h.Labels, &now
			f.planes[i].d.Roles, f.planes[i].d.Harnesses = h.RolesOrMCP(), h.Harnesses
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeStore) Touch(ctx context.Context, s db.Session, id string, now time.Time) (bool, error) {
	for i := range f.planes {
		if f.planes[i].d.ID == id && f.planes[i].d.RevokedAt == nil {
			f.planes[i].d.LastSeenAt = &now
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeStore) Settings(_ context.Context, s db.Session) (domain.Settings, error) {
	if st, ok := f.settings[s.Workspace().ID()]; ok {
		return st, nil
	}
	return domain.DefaultSettings(), nil
}

func (f *fakeStore) PutSettings(_ context.Context, s db.Session, st domain.Settings, _ string, _ time.Time) error {
	if f.settings == nil {
		f.settings = map[string]domain.Settings{}
	}
	f.settings[s.Workspace().ID()] = st
	return nil
}

// fakeGraph holds tuples; admins of a workspace manage it and its machines.
type fakeGraph struct {
	mu     sync.Mutex
	tuples map[authz.Tuple]bool
	admins map[string]string // user -> workspace
	down   bool
}

func newGraph() *fakeGraph {
	return &fakeGraph{tuples: map[authz.Tuple]bool{}, admins: map[string]string{admin: ws1}}
}

func (g *fakeGraph) Check(_ context.Context, subject, relation, objectType, objectID string) (bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.down {
		return false, &authz.UnavailableError{Op: "check", Err: errors.New("down")}
	}
	obj := authz.ObjectRef(objectType, objectID)
	switch relation {
	case authz.DataplanesManage:
		return objectType == authz.TypeWorkspace && g.admins[userOf(subject)] == objectID, nil
	case authz.CanManage:
		for t := range g.tuples {
			if t.Object == obj && t.Relation == authz.RelWorkspace && g.admins[userOf(subject)] == workspaceOf(t.User) {
				return true, nil
			}
		}
		return false, nil
	default:
		return g.tuples[authz.Tuple{User: subject, Relation: relation, Object: obj}], nil
	}
}

func userOf(subject string) string { _, id := authz.SplitObject(subject); return id }

func workspaceOf(user string) string { _, id := authz.SplitObject(user); return id }

func (g *fakeGraph) BatchCheck(ctx context.Context, items []authz.CheckItem) ([]bool, error) {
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

func (g *fakeGraph) Write(_ context.Context, writes, deletes []authz.Tuple) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.down {
		return &authz.UnavailableError{Op: "write", Err: errors.New("down")}
	}
	for _, t := range writes {
		g.tuples[t] = true
	}
	for _, t := range deletes {
		delete(g.tuples, t)
	}
	return nil
}

type fakeLinks struct {
	up      map[string]bool
	dropped []string
}

func (l *fakeLinks) Connected(_ context.Context, ids []string) (map[string]bool, error) {
	out := map[string]bool{}
	for _, id := range ids {
		if l.up[id] {
			out[id] = true
		}
	}
	return out, nil
}

func (l *fakeLinks) Disconnect(_ context.Context, id string) error {
	delete(l.up, id)
	l.dropped = append(l.dropped, id)
	return nil
}

type fixture struct {
	reads   int
	svc     *Service
	store   *fakeStore
	graph   *fakeGraph
	clients *fakeClients
	turns   *fakeTurns
	links   *fakeLinks
	now     time.Time
}

// fakeClients records the machines whose harness clients a revoke unbound;
// each machine has the clients on.
type fakeClients struct {
	unbound []string
	on      map[string][]string
}

func (c *fakeClients) UnbindMachine(_ context.Context, _ db.Session, machineID string) ([]string, error) {
	c.unbound = append(c.unbound, machineID)
	return c.on[machineID], nil
}

// fakeTurns records the clients whose turns in progress were stopped, and why.
type fakeTurns struct{ stopped []string }

func (t *fakeTurns) StopClientTurns(_ context.Context, ws scope.Workspace, clientID, reason string) error {
	t.stopped = append(t.stopped, ws.ID()+"/"+clientID+": "+reason)
	return nil
}

func newFixture() *fixture {
	f := &fixture{store: &fakeStore{}, graph: newGraph(), links: &fakeLinks{up: map[string]bool{}}, clients: &fakeClients{}, turns: &fakeTurns{},
		now: time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)}
	f.svc = New(Deps{DB: fakeDB{reads: &f.reads}, Store: f.store, Graph: f.graph, Links: f.links, Clients: f.clients, Turns: f.turns, MaxMachines: maxMachines, Reconnect: reconnect, Now: func() time.Time { return f.now },
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	return f
}

func caller(t *testing.T, user, workspace string) authn.Caller {
	t.Helper()
	ws, err := scope.NewWorkspace(workspace, workspace)
	if err != nil {
		t.Fatal(err)
	}
	return authn.Caller{Principal: authn.Principal{UserID: user}, Workspace: ws}
}

const maxMachines = 8

const reconnect = 40 * time.Second

// join admits a machine with a token whose admins gave it labels.
func (f *fixture) join(t *testing.T, name string, labels map[string]string) domain.Joined {
	t.Helper()
	_, secret, err := f.svc.CreateJoinToken(context.Background(), caller(t, admin, ws1), domain.NewJoinToken{Name: "fleet", Labels: labels})
	if err != nil {
		t.Fatal(err)
	}
	j, err := f.svc.Join(context.Background(), domain.JoinRequest{Token: secret, Name: name})
	if err != nil {
		t.Fatal(err)
	}
	return j
}

func TestOnlyAManagerHandlesJoinTokens(t *testing.T) {
	f := newFixture()
	ctx := context.Background()
	if _, _, err := f.svc.CreateJoinToken(ctx, caller(t, "member-1", ws1), domain.NewJoinToken{Name: "fleet"}); !errors.Is(err, authz.ErrDenied) {
		t.Fatalf("a member created a token: %v", err)
	}
	if _, err := f.svc.ListJoinTokens(ctx, caller(t, admin, ws2)); !errors.Is(err, authz.ErrDenied) {
		t.Fatalf("an admin of another workspace listed tokens: %v", err)
	}
	f.graph.down = true
	if _, _, err := f.svc.CreateJoinToken(ctx, caller(t, admin, ws1), domain.NewJoinToken{Name: "fleet"}); err == nil || errors.Is(err, authz.ErrDenied) {
		t.Fatalf("an unreachable graph was not an error: %v", err)
	}
}

func TestAJoinTokenIsShownOnceAndStoredByItsHash(t *testing.T) {
	f := newFixture()
	tok, secret, err := f.svc.CreateJoinToken(context.Background(), caller(t, admin, ws1), domain.NewJoinToken{Name: "fleet"})
	if err != nil {
		t.Fatal(err)
	}
	if !domain.IsSecret(secret, domain.JoinTokenKind) || tok.Prefix == "" || f.store.tokens[0].hash != domain.HashSecret(secret) {
		t.Fatalf("token %+v secret %q stored %+v", tok, secret, f.store.tokens)
	}
}

func TestAJoinTokenAdmitsMachinesUntilRevokedOrExpired(t *testing.T) {
	f := newFixture()
	ctx := context.Background()
	c := caller(t, admin, ws1)
	expiry := f.now.Add(time.Hour)
	tok, secret, err := f.svc.CreateJoinToken(ctx, c, domain.NewJoinToken{Name: "fleet", ExpiresAt: &expiry})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"box-1", "box-2"} {
		j, err := f.svc.Join(ctx, domain.JoinRequest{Token: secret, Name: name})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if j.WorkspaceID != ws1 || !domain.IsSecret(j.Key, domain.KeyKind) {
			t.Fatalf("joined %+v", j)
		}
		if !f.graph.tuples[boundTuple(ws1, j.ID)] {
			t.Fatalf("%s is not bound to its workspace in the graph", name)
		}
	}
	f.now = expiry
	if _, err := f.svc.Join(ctx, domain.JoinRequest{Token: secret, Name: "late"}); !errors.Is(err, domain.ErrJoinRefused) {
		t.Fatalf("an expired token admitted: %v", err)
	}
	f.now = expiry.Add(-time.Minute)
	if err := f.svc.RevokeJoinToken(ctx, c, tok.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Join(ctx, domain.JoinRequest{Token: secret, Name: "after"}); !errors.Is(err, domain.ErrJoinRefused) {
		t.Fatalf("a revoked token admitted: %v", err)
	}
	if _, err := f.svc.Join(ctx, domain.JoinRequest{Token: "aadpj_" + secret[6:len(secret)-1] + "0", Name: "guess"}); !errors.Is(err, domain.ErrJoinRefused) {
		t.Fatalf("an unknown token admitted: %v", err)
	}
	if err := f.svc.RevokeJoinToken(ctx, caller(t, admin, ws1), "6f1b0c1e-8a7b-4c55-9d43-2a3c1a0b9e11"); !errors.Is(err, domain.ErrJoinTokenNotFound) {
		t.Fatalf("revoked a token that is not there: %v", err)
	}
}

func TestAKeyAuthenticatesItsMachineUntilRevoked(t *testing.T) {
	f := newFixture()
	ctx := context.Background()
	j := f.join(t, "box-1", nil)
	d, err := f.svc.Authenticate(ctx, j.Key)
	if err != nil || d.ID != j.ID {
		t.Fatalf("%+v %v", d, err)
	}
	if _, err := f.svc.Authenticate(ctx, "aadpj_"+j.Key[6:]); !errors.Is(err, domain.ErrKeyRefused) || errors.Is(err, domain.ErrRevoked) {
		t.Fatalf("a join-token-shaped key authenticated, or was called revoked: %v", err)
	}
	f.links.up[j.ID] = true
	f.clients.on = map[string][]string{j.ID: {"client-1", "client-2"}}
	if err := f.svc.RevokeDataplane(ctx, caller(t, admin, ws1), j.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Authenticate(ctx, j.Key); !errors.Is(err, domain.ErrRevoked) {
		t.Fatalf("a revoked key authenticated, or was not told it is revoked: %v", err)
	}
	if f.graph.tuples[boundTuple(ws1, j.ID)] || len(f.links.dropped) != 1 {
		t.Fatalf("revoking left the binding or the socket: %v %v", f.graph.tuples, f.links.dropped)
	}
	if err := f.svc.Alive(ctx, ws1, j.ID); !errors.Is(err, domain.ErrRevoked) {
		t.Fatalf("a revoked machine stays alive: %v", err)
	}
	if len(f.clients.unbound) != 1 || f.clients.unbound[0] != j.ID {
		t.Fatalf("revoking left its harness clients bound: %v", f.clients.unbound)
	}
	reason := ": The machine this client's turns ran on was revoked."
	if want := []string{ws1 + "/client-1" + reason, ws1 + "/client-2" + reason}; !slices.Equal(f.turns.stopped, want) {
		t.Fatalf("revoking stopped %v, want %v", f.turns.stopped, want)
	}
}

// TestOnlyAMachineThatHostsMCPTakesWorkloads pins ADR-0076's roles: a machine that said it runs
// only harness turns is neither placed on nor usable for an MCP workload, and reads as what it said.
func TestOnlyAMachineThatHostsMCPTakesWorkloads(t *testing.T) {
	f := newFixture()
	ctx := context.Background()
	both := f.join(t, "both", nil)
	turns := f.join(t, "turns", nil)
	for id, h := range map[string]domain.Hello{
		both.ID:  {Roles: []string{api.RoleMCP, api.RoleHarness}, Harnesses: []string{"codex"}},
		turns.ID: {Roles: []string{api.RoleHarness}, Harnesses: []string{"claude"}},
	} {
		f.links.up[id] = true
		for i := range f.store.planes {
			if f.store.planes[i].d.ID == id {
				f.store.planes[i].d.Roles, f.store.planes[i].d.Harnesses = h.RolesOrMCP(), h.Harnesses
			}
		}
	}
	if _, err := f.svc.PutSettings(ctx, caller(t, admin, ws1), domain.Settings{Execution: domain.ExecutionDataplanes}); err != nil {
		t.Fatal(err)
	}
	p, err := f.svc.Placement(ctx, ws1)
	if err != nil || len(p.Connected) != 1 || p.Connected[0] != both.ID {
		t.Fatalf("placement %+v %v", p, err)
	}
	if err := f.svc.Usable(ctx, ws1, turns.ID); !errors.Is(err, api.ErrUnavailable) {
		t.Fatalf("a harness-only machine was usable for a workload: %v", err)
	}
	m, found, err := f.svc.Machine(ctx, ws1, turns.ID)
	if err != nil || !found || m.Has(api.RoleMCP) || !m.Has(api.RoleHarness) || len(m.Harnesses) != 1 || m.Harnesses[0] != "claude" {
		t.Fatalf("machine %+v %v %v", m, found, err)
	}
}

func TestAMachineIsRevokedOnlyByItsWorkspacesManagers(t *testing.T) {
	f := newFixture()
	j := f.join(t, "box-1", nil)
	f.graph.admins["admin-2"] = ws2
	if err := f.svc.RevokeDataplane(context.Background(), caller(t, "admin-2", ws2), j.ID); !errors.Is(err, domain.ErrDataplaneNotFound) {
		t.Fatalf("another workspace's admin revoked it: %v", err)
	}
	if f.store.planes[0].d.RevokedAt != nil {
		t.Fatal("revoked anyway")
	}
}

func TestListingMachinesChecksEachAndTellsWhichAreConnected(t *testing.T) {
	f := newFixture()
	a := f.join(t, "box-1", nil)
	b := f.join(t, "box-2", nil)
	f.links.up[a.ID] = true
	delete(f.graph.tuples, boundTuple(ws1, b.ID))
	got, err := f.svc.ListDataplanes(context.Background(), caller(t, admin, ws1))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != a.ID || !got[0].Connected {
		t.Fatalf("%+v", got)
	}
}

func TestPlacementIsThePlatformUntilTheWorkspaceChoosesItsMachines(t *testing.T) {
	f := newFixture()
	ctx := context.Background()
	j := f.join(t, "box-1", nil)
	f.links.up[j.ID] = true
	p, err := f.svc.Placement(ctx, ws1)
	if err != nil || p.OnMachines {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err := f.svc.PutSettings(ctx, caller(t, admin, ws1), domain.Settings{Execution: domain.ExecutionDataplanes}); err != nil {
		t.Fatal(err)
	}
	p, err = f.svc.Placement(ctx, ws1)
	if err != nil || !p.OnMachines || len(p.Connected) != 1 || p.Connected[0] != j.ID {
		t.Fatalf("%+v %v", p, err)
	}
}

func TestPlacementOffersOnlyConnectedBoundMachinesTheSelectorAdmits(t *testing.T) {
	f := newFixture()
	ctx := context.Background()
	eu := f.join(t, "eu-1", map[string]string{"region": "eu"})
	us := f.join(t, "us-1", map[string]string{"region": "us"})
	offline := f.join(t, "eu-2", map[string]string{"region": "eu"})
	unbound := f.join(t, "eu-3", map[string]string{"region": "eu"})
	revoked := f.join(t, "eu-4", map[string]string{"region": "eu"})
	for _, id := range []string{eu.ID, us.ID, unbound.ID, revoked.ID} {
		f.links.up[id] = true
	}
	_ = offline
	delete(f.graph.tuples, boundTuple(ws1, unbound.ID))
	if err := f.svc.RevokeDataplane(ctx, caller(t, admin, ws1), revoked.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.PutSettings(ctx, caller(t, admin, ws1), domain.Settings{Execution: domain.ExecutionDataplanes, Selector: domain.Selector{"region": "eu"}}); err != nil {
		t.Fatal(err)
	}
	p, err := f.svc.Placement(ctx, ws1)
	if err != nil || !p.OnMachines || len(p.Connected) != 1 || p.Connected[0] != eu.ID {
		t.Fatalf("%+v %v", p, err)
	}
	f.links.up = map[string]bool{}
	p, err = f.svc.Placement(ctx, ws1)
	if err != nil || !p.OnMachines || len(p.Connected) != 0 {
		t.Fatalf("with none connected the workspace still runs on its machines only: %+v %v", p, err)
	}
}

func TestPlacementFailsClosedWhenTheGraphIsDown(t *testing.T) {
	f := newFixture()
	ctx := context.Background()
	j := f.join(t, "box-1", nil)
	f.links.up[j.ID] = true
	if _, err := f.svc.PutSettings(ctx, caller(t, admin, ws1), domain.Settings{Execution: domain.ExecutionDataplanes}); err != nil {
		t.Fatal(err)
	}
	f.graph.down = true
	if _, err := f.svc.Placement(ctx, ws1); err == nil {
		t.Fatal("placement answered without the graph")
	}
	if err := f.svc.Usable(ctx, ws1, j.ID); err == nil || errors.Is(err, api.ErrUnavailable) {
		t.Fatalf("usable answered without the graph: %v", err)
	}
}

func TestAMachineIsUsableOnlyByItsWorkspaceWhileConnected(t *testing.T) {
	f := newFixture()
	ctx := context.Background()
	j := f.join(t, "box-1", nil)
	if err := f.svc.Usable(ctx, ws1, j.ID); !errors.Is(err, api.ErrUnavailable) {
		t.Fatalf("an unconnected machine was usable: %v", err)
	}
	f.links.up[j.ID] = true
	if err := f.svc.Usable(ctx, ws1, j.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Usable(ctx, ws2, j.ID); !errors.Is(err, api.ErrUnavailable) {
		t.Fatalf("another workspace may use it: %v", err)
	}
	delete(f.graph.tuples, boundTuple(ws1, j.ID))
	if err := f.svc.Usable(ctx, ws1, j.ID); !errors.Is(err, api.ErrUnavailable) {
		t.Fatalf("a machine the graph does not bind was usable: %v", err)
	}
}

func TestSettingsRefuseASelectorOnThePlatform(t *testing.T) {
	f := newFixture()
	_, err := f.svc.PutSettings(context.Background(), caller(t, admin, ws1), domain.Settings{Execution: domain.ExecutionPlatform, Selector: domain.Selector{"a": "b"}})
	var invalid *domain.InvalidError
	if !errors.As(err, &invalid) {
		t.Fatalf("%v", err)
	}
}

func TestPlacementSelectsByTheLabelsAdminsGaveNotThoseAMachineClaims(t *testing.T) {
	f := newFixture()
	ctx := context.Background()
	c := caller(t, admin, ws1)
	_, secret, err := f.svc.CreateJoinToken(ctx, c, domain.NewJoinToken{Name: "dev boxes", Labels: map[string]string{"env": "dev"}})
	if err != nil {
		t.Fatal(err)
	}
	j, err := f.svc.Join(ctx, domain.JoinRequest{Token: secret, Name: "box-1", Labels: map[string]string{"env": "prod"}})
	if err != nil {
		t.Fatal(err)
	}
	d, err := f.svc.Authenticate(ctx, j.Key)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Hello(ctx, d, domain.Hello{Name: "box-1", Labels: map[string]string{"env": "prod"}}); err != nil {
		t.Fatal(err)
	}
	f.links.up[j.ID] = true
	if _, err := f.svc.PutSettings(ctx, c, domain.Settings{Execution: domain.ExecutionDataplanes, Selector: domain.Selector{"env": "prod"}}); err != nil {
		t.Fatal(err)
	}
	p, err := f.svc.Placement(ctx, ws1)
	if err != nil || len(p.Connected) != 0 {
		t.Fatalf("a machine that calls itself prod was placed on: %+v %v", p, err)
	}
	machines, err := f.svc.ListDataplanes(ctx, c)
	if err != nil || len(machines) != 1 || machines[0].Labels["env"] != "dev" || machines[0].ReportedLabels["env"] != "prod" {
		t.Fatalf("labels %+v %v", machines, err)
	}
	if _, err := f.svc.SetDataplaneLabels(ctx, caller(t, "member-1", ws1), j.ID, map[string]string{"env": "prod"}); !errors.Is(err, domain.ErrDataplaneNotFound) {
		t.Fatalf("a member set a machine's labels: %v", err)
	}
	if _, err := f.svc.SetDataplaneLabels(ctx, c, j.ID, map[string]string{"bad key!": "x"}); err == nil {
		t.Fatal("an invalid label was set")
	}
	m, err := f.svc.SetDataplaneLabels(ctx, c, j.ID, map[string]string{"env": "prod"})
	if err != nil || m.Labels["env"] != "prod" {
		t.Fatalf("%+v %v", m, err)
	}
	p, err = f.svc.Placement(ctx, ws1)
	if err != nil || len(p.Connected) != 1 || p.Connected[0] != j.ID {
		t.Fatalf("the admin's label did not place: %+v %v", p, err)
	}
}

func TestAJoinTokenAdmitsAtMostItsMaximum(t *testing.T) {
	f := newFixture()
	ctx := context.Background()
	two := 2
	_, secret, err := f.svc.CreateJoinToken(ctx, caller(t, admin, ws1), domain.NewJoinToken{Name: "pair", MaxUses: &two})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"box-1", "box-2"} {
		if _, err := f.svc.Join(ctx, domain.JoinRequest{Token: secret, Name: name}); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if _, err := f.svc.Join(ctx, domain.JoinRequest{Token: secret, Name: "box-3"}); !errors.Is(err, domain.ErrJoinRefused) {
		t.Fatalf("a token admitted past its maximum: %v", err)
	}
	zero := 0
	if _, _, err := f.svc.CreateJoinToken(ctx, caller(t, admin, ws1), domain.NewJoinToken{Name: "none", MaxUses: &zero}); err == nil {
		t.Fatal("a token admitting no machine was created")
	}
}

func TestAWorkspaceHoldsAtMostItsCapOfLiveMachines(t *testing.T) {
	f := newFixture()
	ctx := context.Background()
	c := caller(t, admin, ws1)
	_, secret, err := f.svc.CreateJoinToken(ctx, c, domain.NewJoinToken{Name: "fleet"})
	if err != nil {
		t.Fatal(err)
	}
	var first domain.Joined
	for i := range maxMachines {
		j, err := f.svc.Join(ctx, domain.JoinRequest{Token: secret, Name: "box"})
		if err != nil {
			t.Fatalf("machine %d: %v", i, err)
		}
		if i == 0 {
			first = j
		}
	}
	if _, err := f.svc.Join(ctx, domain.JoinRequest{Token: secret, Name: "one-too-many"}); !errors.Is(err, domain.ErrMachineLimit) {
		t.Fatalf("the workspace went past its cap: %v", err)
	}
	if err := f.svc.RevokeDataplane(ctx, c, first.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Join(ctx, domain.JoinRequest{Token: secret, Name: "replacement"}); err != nil {
		t.Fatalf("a revoked machine still counts against the cap: %v", err)
	}
}

// Placement runs on every start of every workload, the platform's too: one
// read of the workspace, whichever way it runs.
func TestPlacementReadsTheWorkspaceOnce(t *testing.T) {
	f := newFixture()
	ctx := context.Background()
	j := f.join(t, "box-1", nil)
	f.links.up[j.ID] = true
	f.reads = 0
	if p, err := f.svc.Placement(ctx, ws1); err != nil || p.OnMachines || f.reads != 1 {
		t.Fatalf("platform: %+v %v, %d reads", p, err, f.reads)
	}
	if _, err := f.svc.PutSettings(ctx, caller(t, admin, ws1), domain.Settings{Execution: domain.ExecutionDataplanes}); err != nil {
		t.Fatal(err)
	}
	f.reads = 0
	if p, err := f.svc.Placement(ctx, ws1); err != nil || len(p.Connected) != 1 || f.reads != 1 {
		t.Fatalf("machines: %+v %v, %d reads", p, err, f.reads)
	}
}

// A deployment without data planes admits no machine and moves no workspace
// onto its machines; a workspace may still go back to the platform.
func TestWithoutDataPlanesNoTokenIsCreatedAndNoWorkspaceMovesOntoMachines(t *testing.T) {
	f := newFixture()
	f.svc.d.Off = true
	ctx := context.Background()
	if _, _, err := f.svc.CreateJoinToken(ctx, caller(t, "someone", ws1), domain.NewJoinToken{Name: "fleet"}); !errors.Is(err, authz.ErrDenied) {
		t.Fatalf("a non-manager: %v", err)
	}
	if _, _, err := f.svc.CreateJoinToken(ctx, caller(t, admin, ws1), domain.NewJoinToken{Name: "fleet"}); !errors.Is(err, domain.ErrOff) {
		t.Fatalf("join token: %v", err)
	}
	if _, err := f.svc.PutSettings(ctx, caller(t, admin, ws1), domain.Settings{Execution: domain.ExecutionDataplanes}); !errors.Is(err, domain.ErrOff) {
		t.Fatalf("execution on machines: %v", err)
	}
	if _, err := f.svc.PutSettings(ctx, caller(t, admin, ws1), domain.Settings{Execution: domain.ExecutionPlatform}); err != nil {
		t.Fatalf("execution on the platform: %v", err)
	}
	if len(f.store.tokens) != 0 || f.store.settings[ws1].Execution != domain.ExecutionPlatform {
		t.Fatalf("stored: %+v %+v", f.store.tokens, f.store.settings)
	}
}

// Without data planes a workspace that chose its machines is stranded: each
// start reads the workspace's execution once, so a change on any process
// counts at the next start.
func TestWithoutDataPlanesAWorkspaceOnItsMachinesIsStranded(t *testing.T) {
	f := newFixture()
	ctx := context.Background()
	if _, err := f.svc.PutSettings(ctx, caller(t, admin, ws1), domain.Settings{Execution: domain.ExecutionDataplanes}); err != nil {
		t.Fatal(err)
	}
	f.svc.d.Off = true
	f.reads = 0
	if on, err := f.svc.Stranded(ctx, ws2); err != nil || on || f.reads != 1 {
		t.Fatalf("a workspace on the platform: %v %v, %d reads", on, err, f.reads)
	}
	if on, err := f.svc.Stranded(ctx, ws1); err != nil || !on || f.reads != 2 {
		t.Fatalf("a workspace on its machines: %v %v, %d reads", on, err, f.reads)
	}
	if _, err := f.svc.PutSettings(ctx, caller(t, admin, ws1), domain.Settings{Execution: domain.ExecutionPlatform}); err != nil {
		t.Fatal(err)
	}
	if on, err := f.svc.Stranded(ctx, ws1); err != nil || on {
		t.Fatalf("a workspace back on the platform: %v %v", on, err)
	}
}

// A machine whose socket ended within the grace is reconnecting: its
// workloads wait for it. One not seen for longer is gone.
func TestAMachineSeenWithinTheGraceIsReconnecting(t *testing.T) {
	f := newFixture()
	ctx := context.Background()
	j := f.join(t, "box-1", nil)
	if err := f.svc.Usable(ctx, ws1, j.ID); !errors.Is(err, api.ErrNotConnected) || errors.Is(err, api.ErrReconnecting) {
		t.Fatalf("a machine never connected: %v", err)
	}
	f.links.up[j.ID] = true
	if err := f.svc.Alive(ctx, ws1, j.ID); err != nil {
		t.Fatal(err)
	}
	delete(f.links.up, j.ID)
	f.now = f.now.Add(reconnect - time.Second)
	if err := f.svc.Usable(ctx, ws1, j.ID); !errors.Is(err, api.ErrReconnecting) {
		t.Fatalf("within the grace: %v", err)
	}
	f.now = f.now.Add(2 * time.Second)
	if err := f.svc.Usable(ctx, ws1, j.ID); !errors.Is(err, api.ErrNotConnected) || errors.Is(err, api.ErrReconnecting) {
		t.Fatalf("past the grace: %v", err)
	}
}
