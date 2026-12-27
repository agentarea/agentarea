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

	"github.com/google/uuid"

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
	tokens []tokenRow
	planes []row
	creds  []domain.RegistryCredential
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

func (f *fakeStore) LiveDataplanes(_ context.Context, s db.Session, ownerID string, now time.Time) (int, error) {
	n := 0
	for _, r := range f.planes {
		seen := r.d.LastSeenAt != nil && !r.d.LastSeenAt.Before(now.Add(-domain.SeenWithin))
		joined := r.d.LastSeenAt == nil && !r.d.CreatedAt.Before(now.Add(-domain.JoinedWithin))
		if r.d.WorkspaceID == s.Workspace().ID() && r.d.RevokedAt == nil && r.d.OwnerID == ownerID && (seen || joined) {
			n++
		}
	}
	return n, nil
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

func (f *fakeStore) Named(_ context.Context, s db.Session, name string) ([]string, error) {
	var out []string
	for _, r := range f.planes {
		if r.d.WorkspaceID == s.Workspace().ID() && r.d.RevokedAt == nil && r.d.Name == name {
			out = append(out, r.d.ID)
		}
	}
	return out, nil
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
			f.planes[i].d.LastSeenAt = &now
			f.planes[i].d.Capacity, f.planes[i].d.CapacityAt = h.Capacity, &now
			f.planes[i].d.Roles, f.planes[i].d.Harnesses = h.RolesOrMCP(), h.Harnesses
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeStore) Touch(_ context.Context, _ db.Session, id string, c *api.Capacity, now time.Time) (bool, error) {
	for i := range f.planes {
		if f.planes[i].d.ID == id && f.planes[i].d.RevokedAt == nil {
			f.planes[i].d.LastSeenAt = &now
			if c != nil {
				f.planes[i].d.Capacity, f.planes[i].d.CapacityAt = c, &now
			}
			return true, nil
		}
	}
	return false, nil
}

// fakeGraph holds tuples; admins of a workspace manage it and its machines.
type fakeGraph struct {
	mu     sync.Mutex
	tuples map[authz.Tuple]bool
	admins map[string]string // user -> workspace
	// members are the workspace's people who are not its admins.
	members map[string]string
	down    bool
}

func newGraph() *fakeGraph {
	return &fakeGraph{tuples: map[authz.Tuple]bool{}, admins: map[string]string{admin: ws1}, members: map[string]string{}}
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
	case authz.DataplanesJoinPersonal:
		return objectType == authz.TypeWorkspace && (g.admins[userOf(subject)] == objectID || g.members[userOf(subject)] == objectID), nil
	case authz.CanManage, authz.CanRun:
		// model.fga, whose own tests cover it.
		for t := range g.tuples {
			if t.Object != obj || t.Relation != authz.RelWorkspace {
				continue
			}
			ws, user := workspaceOf(t.User), userOf(subject)
			owner := g.tuples[authz.Tuple{User: subject, Relation: authz.RelOwner, Object: obj}] && (g.members[user] == ws || g.admins[user] == ws)
			personal := g.tuples[authz.Tuple{User: authz.EveryUser, Relation: authz.RelPersonal, Object: obj}]
			if owner || (g.admins[user] == ws && (relation == authz.CanManage || !personal)) {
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
type fakeTurns struct {
	stopped []string
	err     error
}

func (t *fakeTurns) StopClientTurns(_ context.Context, ws scope.Workspace, clientID, reason string) error {
	t.stopped = append(t.stopped, ws.ID()+"/"+clientID+": "+reason)
	return t.err
}

func newFixture() *fixture {
	f := &fixture{store: &fakeStore{}, graph: newGraph(), links: &fakeLinks{up: map[string]bool{}}, clients: &fakeClients{}, turns: &fakeTurns{},
		now: time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)}
	f.svc = New(Deps{DB: fakeDB{reads: &f.reads}, Store: f.store, Graph: f.graph, Links: f.links, Clients: f.clients, Turns: f.turns, MaxMachines: maxMachines, Reconnect: reconnect, CapacityFresh: capacityFresh,
		Now: func() time.Time { return f.now },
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

const capacityFresh = 30 * time.Second

// join admits a machine into ws1.
func (f *fixture) join(t *testing.T, name string) domain.Joined {
	t.Helper()
	_, secret, err := f.svc.CreateJoinToken(context.Background(), caller(t, admin, ws1), domain.NewJoinToken{Name: "fleet"})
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
	j := f.join(t, "box-1")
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
	if err := f.svc.Alive(ctx, ws1, j.ID, nil); !errors.Is(err, domain.ErrRevoked) {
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

// A revoked machine loses its socket, and every client's turns are asked to stop, even when
// stopping them fails.
func TestRevokingDropsTheSocketThoughTheTurnsCannotBeStopped(t *testing.T) {
	f := newFixture()
	ctx := context.Background()
	j := f.join(t, "box-1")
	f.clients.on = map[string][]string{j.ID: {"client-1", "client-2"}}
	f.turns.err = errors.New("temporal is down")
	if err := f.svc.RevokeDataplane(ctx, caller(t, admin, ws1), j.ID); !errors.Is(err, f.turns.err) {
		t.Fatalf("revoke: %v", err)
	}
	if !slices.Equal(f.links.dropped, []string{j.ID}) || len(f.turns.stopped) != 2 {
		t.Fatalf("dropped %v, stopped %v", f.links.dropped, f.turns.stopped)
	}
}

// TestOnlyAMachineThatHostsMCPTakesWorkloads pins ADR-0076's roles: a machine that said it runs
// only harness turns is not usable for an MCP workload, and reads as what it said.
func TestOnlyAMachineThatHostsMCPTakesWorkloads(t *testing.T) {
	f := newFixture()
	ctx := context.Background()
	both := f.join(t, "both")
	turns := f.join(t, "turns")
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
	j := f.join(t, "box-1")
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
	a := f.join(t, "box-1")
	b := f.join(t, "box-2")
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

func TestPlacementFailsClosedWhenTheGraphIsDown(t *testing.T) {
	f := newFixture()
	ctx := context.Background()
	j := f.join(t, "box-1")
	f.links.up[j.ID] = true
	f.graph.down = true
	if err := f.svc.Choose(ctx, caller(t, admin, ws1), j.ID); err == nil || errors.Is(err, api.ErrNotChoosable) {
		t.Fatalf("a machine was chosen without the graph: %v", err)
	}
	if err := f.svc.Usable(ctx, ws1, j.ID); err == nil || errors.Is(err, api.ErrUnavailable) {
		t.Fatalf("usable answered without the graph: %v", err)
	}
}

func TestAMachineIsUsableOnlyByItsWorkspaceWhileConnected(t *testing.T) {
	f := newFixture()
	ctx := context.Background()
	j := f.join(t, "box-1")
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

// A deployment without data planes admits no machine, and no connection
// names one.
func TestWithoutDataPlanesNoTokenIsCreatedAndNoMachineIsChosen(t *testing.T) {
	f := newFixture()
	f.svc.d.Off = true
	ctx := context.Background()
	if _, _, err := f.svc.CreateJoinToken(ctx, caller(t, "someone", ws1), domain.NewJoinToken{Name: "fleet"}); !errors.Is(err, authz.ErrDenied) {
		t.Fatalf("a non-manager: %v", err)
	}
	if _, _, err := f.svc.CreateJoinToken(ctx, caller(t, admin, ws1), domain.NewJoinToken{Name: "fleet"}); !errors.Is(err, domain.ErrOff) {
		t.Fatalf("join token: %v", err)
	}
	if len(f.store.tokens) != 0 {
		t.Fatalf("stored: %+v", f.store.tokens)
	}
	f.store.planes = append(f.store.planes, row{d: domain.Dataplane{ID: uuid.NewString(), WorkspaceID: ws1, Name: "box-1"}})
	f.graph.tuples[boundTuple(ws1, f.store.planes[0].d.ID)] = true
	if err := f.svc.Choose(ctx, caller(t, admin, ws1), f.store.planes[0].d.ID); !errors.Is(err, api.ErrNotChoosable) {
		t.Fatalf("a machine was chosen on a deployment without data planes: %v", err)
	}
}

// A deployment may let only some workspaces have machines: any other gets no
// token, admits no machine and sends none a workload, one it had before too.
func TestAWorkspaceNotOnTheListHasNoMachines(t *testing.T) {
	f := newFixture()
	ctx := context.Background()
	c := caller(t, admin, ws1)
	_, secret, err := f.svc.CreateJoinToken(ctx, c, domain.NewJoinToken{Name: "fleet"})
	if err != nil {
		t.Fatal(err)
	}
	joined, err := f.svc.Join(ctx, domain.JoinRequest{Token: secret, Name: "turns"})
	if err != nil {
		t.Fatal(err)
	}
	key := joined.Key
	id := f.machine(t, "box", 8*gib)
	f.svc.d.Only = []string{ws1}
	if err := errors.Join(f.svc.Choose(ctx, c, id), f.svc.ChooseAny(ctx, c), f.svc.Usable(ctx, ws1, id)); err != nil {
		t.Fatalf("a listed workspace: %v", err)
	}
	f.svc.d.Only = []string{"another"}
	if _, _, err := f.svc.CreateJoinToken(ctx, c, domain.NewJoinToken{Name: "fleet"}); !errors.Is(err, domain.ErrOffHere) {
		t.Errorf("join token: %v", err)
	}
	if _, err := f.svc.Join(ctx, domain.JoinRequest{Token: secret, Name: "box-2"}); !errors.Is(err, domain.ErrJoinRefused) {
		t.Errorf("join: %v", err)
	}
	if err := f.svc.Choose(ctx, c, id); !errors.Is(err, api.ErrNotChoosable) {
		t.Errorf("choose: %v", err)
	}
	if err := f.svc.ChooseAny(ctx, c); !errors.Is(err, api.ErrNotChoosable) {
		t.Errorf("choose any: %v", err)
	}
	if err := f.svc.Usable(ctx, ws1, id); !errors.Is(err, api.ErrUnavailable) {
		t.Errorf("usable: %v", err)
	}
	if _, err := f.svc.Candidates(ctx, ws1); !errors.Is(err, api.ErrNoMachine) {
		t.Errorf("candidates: %v", err)
	}
	if err := f.svc.Leave(ctx, c, id); err != nil {
		t.Errorf("a connection cannot be moved back to the platform: %v", err)
	}
	if _, found, err := f.svc.Machine(ctx, ws1, id); found || err != nil {
		t.Errorf("harness turns are served: %v %v", found, err)
	}
	if _, found, err := f.svc.LockedMachine(ctx, db.NewTxSession(c.Workspace, nil), id); found || err != nil {
		t.Errorf("a client can be bound: %v %v", found, err)
	}
	if _, err := f.svc.AuthenticateMachine(ctx, key); !errors.Is(err, api.ErrKeyRefused) {
		t.Errorf("a machine uploads: %v", err)
	}
}

// A machine whose socket ended within the grace is reconnecting: its
// workloads wait for it. One not seen for longer is gone.
func TestAMachineSeenWithinTheGraceIsReconnecting(t *testing.T) {
	f := newFixture()
	ctx := context.Background()
	j := f.join(t, "box-1")
	if err := f.svc.Usable(ctx, ws1, j.ID); !errors.Is(err, api.ErrNotConnected) || errors.Is(err, api.ErrReconnecting) {
		t.Fatalf("a machine never connected: %v", err)
	}
	f.links.up[j.ID] = true
	if err := f.svc.Alive(ctx, ws1, j.ID, nil); err != nil {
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

// A connection names a machine of its own workspace, not revoked, that the
// graph lets the caller manage (ADR-0077).
func TestAConnectionMayNameOnlyAMachineTheCallerManagesInItsWorkspace(t *testing.T) {
	f := newFixture()
	ctx := context.Background()
	j := f.join(t, "box-1")
	if err := f.svc.Choose(ctx, caller(t, admin, ws1), j.ID); err != nil {
		t.Fatalf("the workspace's admin: %v", err)
	}
	if err := f.svc.Choose(ctx, caller(t, "member-1", ws1), j.ID); !errors.Is(err, api.ErrNotChoosable) {
		t.Fatalf("a member who may not manage the machine: %v", err)
	}
	f.graph.admins["admin-2"] = ws2
	if err := f.svc.Choose(ctx, caller(t, "admin-2", ws2), j.ID); !errors.Is(err, api.ErrNotChoosable) {
		t.Fatalf("another workspace's admin: %v", err)
	}
	if err := f.svc.Choose(ctx, caller(t, admin, ws1), "not-an-id"); !errors.Is(err, api.ErrNotChoosable) {
		t.Fatalf("not an id: %v", err)
	}
	if err := f.svc.Choose(ctx, caller(t, admin, ws1), uuid.NewString()); !errors.Is(err, api.ErrNotChoosable) {
		t.Fatalf("no such machine: %v", err)
	}
	if err := f.svc.RevokeDataplane(ctx, caller(t, admin, ws1), j.ID); err != nil {
		t.Fatal(err)
	}
	f.graph.tuples[boundTuple(ws1, j.ID)] = true
	if err := f.svc.Choose(ctx, caller(t, admin, ws1), j.ID); !errors.Is(err, api.ErrNotChoosable) {
		t.Fatalf("a revoked machine: %v", err)
	}
}

func TestMachinesAreFoundByNameAndNamedByID(t *testing.T) {
	f := newFixture()
	ctx := context.Background()
	a := f.join(t, "box")
	b := f.join(t, "box")
	other := f.join(t, "vps")
	ws, _ := scope.NewWorkspace(ws1, ws1)
	ids, err := f.svc.Named(ctx, ws, "box")
	if err != nil || len(ids) != 2 || ids[0] != a.ID || ids[1] != b.ID {
		t.Fatalf("%v %v", ids, err)
	}
	if err := f.svc.RevokeDataplane(ctx, caller(t, admin, ws1), other.ID); err != nil {
		t.Fatal(err)
	}
	if ids, err := f.svc.Named(ctx, ws, "vps"); err != nil || len(ids) != 0 {
		t.Fatalf("a revoked machine was found by its name: %v %v", ids, err)
	}
	if name, ok, err := f.svc.Name(ctx, ws, other.ID); err != nil || !ok || name != "vps" {
		t.Fatalf("a revoked machine keeps its name: %q %v %v", name, ok, err)
	}
	ws2scope, _ := scope.NewWorkspace(ws2, ws2)
	if _, ok, err := f.svc.Name(ctx, ws2scope, a.ID); err != nil || ok {
		t.Fatalf("another workspace read the machine's name: %v %v", ok, err)
	}
}
