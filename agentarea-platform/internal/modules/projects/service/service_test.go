package service

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	connectionsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/projects/domain"
)

type fakeDB struct{ db.Database }

func (fakeDB) Read(_ context.Context, ws scope.Workspace) (db.Session, func(), error) {
	return db.NewSession(ws, nil), func() {}, nil
}

func (fakeDB) Write(ctx context.Context, ws scope.Workspace, fn func(context.Context, db.Session) error) error {
	return fn(ctx, db.NewTxSession(ws, nil))
}

type row struct {
	ws string
	p  domain.Project
}

type fakeStore struct {
	rows  map[uuid.UUID]row
	links map[string]*domain.Links
}

func newStore() *fakeStore {
	return &fakeStore{rows: map[uuid.UUID]row{}, links: map[string]*domain.Links{}}
}

func (f *fakeStore) Create(_ context.Context, s db.Session, id uuid.UUID, by string, n domain.New, _ time.Time) (domain.Project, error) {
	p := domain.Project{ID: id.String(), WorkspaceID: s.Workspace().ID(), CreatedBy: by, Name: n.Name,
		Description: n.Description, Instructions: n.Instructions, ParentProjectID: n.ParentProjectID}
	f.rows[id] = row{s.Workspace().ID(), p}
	return p, nil
}

func (f *fakeStore) Get(_ context.Context, s db.Session, id uuid.UUID) (domain.Project, bool, error) {
	r, ok := f.rows[id]
	if !ok || r.ws != s.Workspace().ID() {
		return domain.Project{}, false, nil
	}
	return r.p, true, nil
}

func (f *fakeStore) List(_ context.Context, s db.Session, _, _ int32) ([]domain.Project, error) {
	var out []domain.Project
	for _, r := range f.rows {
		if r.ws == s.Workspace().ID() {
			out = append(out, r.p)
		}
	}
	return out, nil
}

func (f *fakeStore) ListByIDs(_ context.Context, s db.Session, ids []uuid.UUID, _, _ int32) ([]domain.Project, error) {
	var out []domain.Project
	for _, id := range ids {
		if r, ok := f.rows[id]; ok && r.ws == s.Workspace().ID() {
			out = append(out, r.p)
		}
	}
	return out, nil
}

func (f *fakeStore) Node(ctx context.Context, s db.Session, id uuid.UUID) (domain.Node, bool, error) {
	p, ok, err := f.Get(ctx, s, id)
	return domain.Node{Name: p.Name, Instructions: p.Instructions, ParentProjectID: p.ParentProjectID}, ok, err
}

func (f *fakeStore) AgentProjects(_ context.Context, s db.Session, agentID uuid.UUID) ([]uuid.UUID, error) {
	var out []uuid.UUID
	for id, l := range f.links {
		if r, ok := f.rows[uuid.MustParse(id)]; ok && r.ws == s.Workspace().ID() && slices.Contains(l.Agents, agentID.String()) {
			out = append(out, uuid.MustParse(id))
		}
	}
	return out, nil
}

func (f *fakeStore) Update(ctx context.Context, s db.Session, id uuid.UUID, p domain.Patch, _ time.Time) (bool, error) {
	cur, ok, _ := f.Get(ctx, s, id)
	if !ok {
		return false, nil
	}
	if p.ParentProjectID.Set {
		cur.ParentProjectID = p.ParentProjectID.Value
	}
	if p.Name != nil {
		cur.Name = *p.Name
	}
	if p.Description.Set {
		cur.Description = p.Description.Value
	}
	if p.Instructions.Set {
		cur.Instructions = p.Instructions.Value
	}
	f.rows[id] = row{s.Workspace().ID(), cur}
	return true, nil
}

func (f *fakeStore) Delete(ctx context.Context, s db.Session, id uuid.UUID) (bool, error) {
	_, ok, _ := f.Get(ctx, s, id)
	delete(f.rows, id)
	return ok, nil
}

func (f *fakeStore) Links(_ context.Context, _ db.Session, ids []uuid.UUID) (map[string]*domain.Links, error) {
	out := map[string]*domain.Links{}
	for _, id := range ids {
		if l, ok := f.links[id.String()]; ok {
			out[id.String()] = l
		} else {
			out[id.String()] = &domain.Links{}
		}
	}
	return out, nil
}

func (f *fakeStore) Link(_ context.Context, _ db.Session, k domain.LinkKind, project, child uuid.UUID) error {
	l, ok := f.links[project.String()]
	if !ok {
		l = &domain.Links{}
		f.links[project.String()] = l
	}
	add := func(ids []string) []string {
		if slices.Contains(ids, child.String()) {
			return ids
		}
		return append(ids, child.String())
	}
	switch k {
	case domain.LinkSkill:
		l.Skills = add(l.Skills)
	case domain.LinkConnection, domain.LinkMCPInstance:
		l.Connections = add(l.Connections)
	case domain.LinkAgent:
		l.Agents = add(l.Agents)
	}
	return nil
}

func (f *fakeStore) Unlink(_ context.Context, _ db.Session, k domain.LinkKind, project, child uuid.UUID) error {
	l, ok := f.links[project.String()]
	if !ok {
		return nil
	}
	drop := func(ids []string) []string {
		return slices.DeleteFunc(ids, func(id string) bool { return id == child.String() })
	}
	switch k {
	case domain.LinkSkill:
		l.Skills = drop(l.Skills)
	case domain.LinkConnection, domain.LinkMCPInstance:
		l.Connections = drop(l.Connections)
	case domain.LinkAgent:
		l.Agents = drop(l.Agents)
	}
	return nil
}

// lookups names what the workspace can see.
// lookups names what it holds; a connection is an MCP server unless kinds says otherwise.
type lookups struct{ names, kinds map[string]string }

func (l lookups) exists(id string) (bool, error) { _, ok := l.names[id]; return ok, nil }

func (l lookups) named(ids []string) (map[string]string, error) {
	out := map[string]string{}
	for _, id := range ids {
		if n, ok := l.names[id]; ok {
			out[id] = n
		}
	}
	return out, nil
}

func (l lookups) AgentIDBySlug(context.Context, scope.Workspace, string) (string, bool, error) {
	return "", false, nil
}

func (l lookups) AgentExists(_ context.Context, _ scope.Workspace, id string) (bool, error) {
	return l.exists(id)
}
func (l lookups) SkillExists(_ context.Context, _ scope.Workspace, id string) (bool, error) {
	return l.exists(id)
}
func (l lookups) MCPInstanceExists(_ context.Context, _ scope.Workspace, id string) (bool, error) {
	return l.exists(id)
}
func (l lookups) AgentNames(_ context.Context, _ scope.Workspace, ids []string) (map[string]string, error) {
	return l.named(ids)
}
func (l lookups) SkillNames(_ context.Context, _ scope.Workspace, ids []string) (map[string]string, error) {
	return l.named(ids)
}
func (l lookups) MCPInstanceNames(_ context.Context, _ scope.Workspace, ids []string) (map[string]string, error) {
	return l.named(ids)
}
func (l lookups) Connections(_ context.Context, _ scope.Workspace, ids []string) (map[string]connectionsapi.ConnectionRef, error) {
	named, err := l.named(ids)
	out := map[string]connectionsapi.ConnectionRef{}
	for id, n := range named {
		kind := connectionsapi.KindMCP
		if k, ok := l.kinds[id]; ok {
			kind = k
		}
		out[id] = connectionsapi.ConnectionRef{Name: n, Kind: kind}
	}
	return out, err
}

func setup(t *testing.T, names map[string]string) (*Service, *fakeStore, scope.Workspace, scope.Workspace) {
	t.Helper()
	ws, err := scope.NewWorkspace(uuid.NewString(), "acme")
	if err != nil {
		t.Fatal(err)
	}
	other, err := scope.NewWorkspace(uuid.NewString(), "other")
	if err != nil {
		t.Fatal(err)
	}
	st := newStore()
	l := lookups{names: names}
	return New(Deps{DB: fakeDB{}, Store: st, Graph: newGraph(), Agents: l, Connections: l}), st, ws, other
}

// graph holds tuples; the answers of a check come from what the test sets.
type graph struct {
	tuples                 []authz.Tuple
	read, write, manage    map[string]bool
	checks, lists, batches int
	writeErr               error
}

func newGraph() *graph {
	return &graph{read: map[string]bool{}, write: map[string]bool{}, manage: map[string]bool{}}
}

func (g *graph) Check(_ context.Context, _, relation, _, id string) (bool, error) {
	g.checks++
	switch relation {
	case authz.CanRead:
		return g.read[id], nil
	case authz.CanWrite:
		return g.write[id], nil
	}
	return g.manage[id], nil
}

func (g *graph) BatchCheck(ctx context.Context, items []authz.CheckItem) ([]bool, error) {
	g.batches++
	out := make([]bool, len(items))
	for i, it := range items {
		out[i], _ = g.Check(ctx, it.Subject, it.Relation, it.ObjectType, it.ObjectID)
	}
	return out, nil
}

func (g *graph) ListObjects(context.Context, string, string, string) ([]string, error) {
	g.lists++
	var out []string
	for id, ok := range g.read {
		if ok {
			out = append(out, id)
		}
	}
	return out, nil
}

func (g *graph) Read(_ context.Context, q authz.Query) ([]authz.Tuple, error) {
	var out []authz.Tuple
	for _, t := range g.tuples {
		if q.Matches(t) {
			out = append(out, t)
		}
	}
	return out, nil
}

func (g *graph) Write(_ context.Context, writes, deletes []authz.Tuple) error {
	if g.writeErr != nil {
		return g.writeErr
	}
	for _, d := range deletes {
		g.tuples = slices.DeleteFunc(g.tuples, func(t authz.Tuple) bool { return t == d })
	}
	for _, w := range writes {
		if !slices.Contains(g.tuples, w) {
			g.tuples = append(g.tuples, w)
		}
	}
	return nil
}

func (g *graph) on(project string) []authz.Tuple {
	var out []authz.Tuple
	for _, t := range g.tuples {
		if t.Object == "project:"+project {
			out = append(out, t)
		}
	}
	return out
}

func graphOf(svc *Service) *graph { return svc.d.Graph.(*graph) }

func callerIn(ws scope.Workspace, user string, folders bool) authn.Caller {
	p := authn.Principal{UserID: user, AccessibleWorkspaces: []string{ws.ID()}}
	if folders {
		p = authn.Principal{UserID: user, FolderWorkspaces: []string{ws.ID()}}
	}
	return authn.Caller{Principal: p, Workspace: ws}
}

func notFound(t *testing.T, err error, label string) {
	t.Helper()
	var nf *domain.NotFoundError
	if !errors.As(err, &nf) || nf.Label != label {
		t.Fatalf("got %v, want %s not found", err, label)
	}
}

func TestCreateRefusesAParentOutsideTheWorkspace(t *testing.T) {
	ctx := context.Background()
	svc, _, ws, other := setup(t, nil)
	foreign, err := svc.Create(ctx, other, "u", domain.New{Name: "F"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.Create(ctx, ws, "u", domain.New{Name: "C", ParentProjectID: &foreign.ID})
	notFound(t, err, "Parent project")
	bad := "not-a-uuid"
	_, err = svc.Create(ctx, ws, "u", domain.New{Name: "C", ParentProjectID: &bad})
	notFound(t, err, "Parent project")
}

func TestUpdateRefusesCycles(t *testing.T) {
	ctx := context.Background()
	svc, _, ws, _ := setup(t, nil)
	root, _ := svc.Create(ctx, ws, "u", domain.New{Name: "R"})
	child, _ := svc.Create(ctx, ws, "u", domain.New{Name: "C", ParentProjectID: &root.ID})
	rootID := uuid.MustParse(root.ID)
	for _, parent := range []string{root.ID, child.ID} {
		_, err := svc.Update(ctx, ws, rootID, domain.Patch{ParentProjectID: domain.Field{Set: true, Value: &parent}})
		if !errors.Is(err, domain.ErrCycle) {
			t.Fatalf("parent %s: got %v", parent, err)
		}
	}
	upper := "  " + child.ID
	_, err := svc.Update(ctx, ws, rootID, domain.Patch{ParentProjectID: domain.Field{Set: true, Value: &upper}})
	notFound(t, err, "Parent project")
	_, err = svc.Update(ctx, ws, uuid.New(), domain.Patch{Name: &root.Name})
	if !errors.Is(err, domain.ErrProjectNotFound) {
		t.Fatalf("missing project: %v", err)
	}
}

func TestLinkChecksProjectThenChildAndListsOnlyVisibleChildren(t *testing.T) {
	ctx := context.Background()
	agent, skill := uuid.NewString(), uuid.NewString()
	svc, st, ws, _ := setup(t, map[string]string{agent: "Helper", skill: "Search"})
	p, _ := svc.Create(ctx, ws, "u", domain.New{Name: "P"})
	id := uuid.MustParse(p.ID)
	notFound(t, svc.Link(ctx, callerIn(ws, "u", false), domain.LinkAgent, uuid.New(), agent), "Project")
	notFound(t, svc.Link(ctx, callerIn(ws, "u", false), domain.LinkAgent, id, uuid.NewString()), "Agent")
	notFound(t, svc.Link(ctx, callerIn(ws, "u", false), domain.LinkConnection, id, "junk"), "Connection")
	if err := svc.Link(ctx, callerIn(ws, "u", false), domain.LinkAgent, id, agent); err != nil {
		t.Fatal(err)
	}
	if err := svc.Link(ctx, callerIn(ws, "u", false), domain.LinkSkill, id, skill); err != nil {
		t.Fatal(err)
	}
	st.links[p.ID].Agents = append(st.links[p.ID].Agents, uuid.NewString())
	got, err := svc.Get(ctx, ws, id)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Agents, []domain.Ref{{ID: agent, Name: "Helper"}}) ||
		!slices.Equal(got.Skills, []domain.Ref{{ID: skill, Name: "Search"}}) ||
		got.Connections == nil || len(got.Connections) != 0 {
		t.Fatalf("links %+v", got)
	}
}

func TestDeleteMissingIsNotFound(t *testing.T) {
	svc, _, ws, _ := setup(t, nil)
	if err := svc.Delete(context.Background(), ws, uuid.New()); !errors.Is(err, domain.ErrProjectNotFound) {
		t.Fatalf("got %v", err)
	}
}

func TestCreateSeedsTheFolderInTheGraph(t *testing.T) {
	ctx := context.Background()
	svc, _, ws, _ := setup(t, nil)
	g := graphOf(svc)
	top, err := svc.Create(ctx, ws, "ann", domain.New{Name: "Top"})
	if err != nil {
		t.Fatal(err)
	}
	sub, err := svc.Create(ctx, ws, "ann", domain.New{Name: "Sub", ParentProjectID: &top.ID})
	if err != nil {
		t.Fatal(err)
	}
	for id, parent := range map[string]string{top.ID: authz.RootProject(ws.ID()), sub.ID: "project:" + top.ID} {
		want := authz.ProjectSeed(id, ws.ID(), nil, "User:ann")
		got := g.on(id)
		if len(got) != 5 || !slices.Contains(got, authz.Tuple{User: parent, Relation: authz.RelParent, Object: "project:" + id}) ||
			!slices.Contains(got, want[0]) || !slices.Contains(got, authz.Tuple{User: "User:ann", Relation: authz.RelManager, Object: "project:" + id}) {
			t.Errorf("tuples of %s: %v", id, got)
		}
	}
}

func TestCreateFailsWhenTheGraphCannotRecordTheFolder(t *testing.T) {
	ctx := context.Background()
	svc, _, ws, _ := setup(t, nil)
	graphOf(svc).writeErr = errors.New("fga down")
	_, err := svc.Create(ctx, ws, "ann", domain.New{Name: "Top"})
	var own *authz.OwnershipError
	if !errors.As(err, &own) {
		t.Fatalf("got %v, want an ownership error", err)
	}
}

func TestUpdateMovesTheParentTuple(t *testing.T) {
	ctx := context.Background()
	svc, _, ws, _ := setup(t, nil)
	g := graphOf(svc)
	a, _ := svc.Create(ctx, ws, "ann", domain.New{Name: "A"})
	b, _ := svc.Create(ctx, ws, "ann", domain.New{Name: "B"})
	parentOf := func(id string) []string {
		var out []string
		for _, t := range g.on(id) {
			if t.Relation == authz.RelParent {
				out = append(out, t.User)
			}
		}
		return out
	}
	into := b.ID
	if _, err := svc.Update(ctx, ws, uuid.MustParse(a.ID), domain.Patch{ParentProjectID: domain.Field{Set: true, Value: &into}}); err != nil {
		t.Fatal(err)
	}
	if got := parentOf(a.ID); !slices.Equal(got, []string{"project:" + b.ID}) {
		t.Fatalf("parent after the move %v", got)
	}
	if _, err := svc.Update(ctx, ws, uuid.MustParse(a.ID), domain.Patch{ParentProjectID: domain.Field{Set: true}}); err != nil {
		t.Fatal(err)
	}
	if got := parentOf(a.ID); !slices.Equal(got, []string{authz.RootProject(ws.ID())}) {
		t.Fatalf("parent after the move to the top %v", got)
	}
	name := "A2"
	before := len(g.tuples)
	if _, err := svc.Update(ctx, ws, uuid.MustParse(a.ID), domain.Patch{Name: &name}); err != nil || len(g.tuples) != before {
		t.Fatalf("a rename touched the graph: %v", err)
	}
}

func TestDeleteRevokesTheFolderAndHandsItsChildrenToTheRoot(t *testing.T) {
	ctx := context.Background()
	svc, _, ws, _ := setup(t, nil)
	g := graphOf(svc)
	top, _ := svc.Create(ctx, ws, "ann", domain.New{Name: "Top"})
	sub, _ := svc.Create(ctx, ws, "ann", domain.New{Name: "Sub", ParentProjectID: &top.ID})
	if err := svc.Delete(ctx, ws, uuid.MustParse(top.ID)); err != nil {
		t.Fatal(err)
	}
	if got := g.on(top.ID); len(got) != 0 {
		t.Fatalf("tuples left on the deleted folder: %v", got)
	}
	if !slices.Contains(g.on(sub.ID), authz.Tuple{User: authz.RootProject(ws.ID()), Relation: authz.RelParent, Object: "project:" + sub.ID}) {
		t.Fatalf("the child is not under the root: %v", g.on(sub.ID))
	}
}

func TestAReaderOfTheRootIsNotAskedAboutFolders(t *testing.T) {
	ctx := context.Background()
	svc, _, ws, _ := setup(t, nil)
	g := graphOf(svc)
	p, _ := svc.Create(ctx, ws, "ann", domain.New{Name: "P"})
	id := uuid.MustParse(p.ID)
	member := callerIn(ws, "bob", false)
	for _, write := range []bool{false, true} {
		if err := svc.Authorize(ctx, member, id, write); err != nil {
			t.Fatalf("write=%v: %v", write, err)
		}
	}
	got, err := svc.ListFor(ctx, member, 100, 0)
	if err != nil || len(got) != 1 {
		t.Fatalf("list %v %v", got, err)
	}
	rights, err := svc.Rights(ctx, member, got)
	if err != nil || len(rights) != 1 || !rights[0].CanWrite || rights[0].CanManage {
		t.Fatalf("rights %v %v", rights, err)
	}
	admin := callerIn(ws, "ann", false)
	admin.AdminWorkspaces = []string{ws.ID()}
	if rights, _ = svc.Rights(ctx, admin, got); !rights[0].CanManage {
		t.Fatal("the folder's creator and the workspace admin manage it")
	}
	if g.checks != 0 || g.lists != 0 || g.batches != 0 {
		t.Fatalf("graph asked: %d checks, %d lists, %d batches", g.checks, g.lists, g.batches)
	}
}

func TestAFolderOnlyCallerReachesWhatTheGraphSays(t *testing.T) {
	ctx := context.Background()
	svc, _, ws, _ := setup(t, nil)
	g := graphOf(svc)
	view, _ := svc.Create(ctx, ws, "ann", domain.New{Name: "View"})
	edit, _ := svc.Create(ctx, ws, "ann", domain.New{Name: "Edit"})
	hidden, _ := svc.Create(ctx, ws, "ann", domain.New{Name: "Hidden"})
	g.read[view.ID], g.read[edit.ID], g.write[edit.ID] = true, true, true
	guest := callerIn(ws, "gil", true)

	if err := svc.Authorize(ctx, guest, uuid.MustParse(view.ID), false); err != nil {
		t.Fatalf("read a viewed folder: %v", err)
	}
	if err := svc.Authorize(ctx, guest, uuid.MustParse(view.ID), true); !errors.Is(err, domain.ErrNotWritable) {
		t.Fatalf("write a viewed folder: %v", err)
	}
	if err := svc.Authorize(ctx, guest, uuid.MustParse(edit.ID), true); err != nil {
		t.Fatalf("write an edited folder: %v", err)
	}
	for _, write := range []bool{false, true} {
		if err := svc.Authorize(ctx, guest, uuid.MustParse(hidden.ID), write); !errors.Is(err, domain.ErrProjectNotFound) {
			t.Fatalf("write=%v on a folder they do not read: %v", write, err)
		}
		if err := svc.Authorize(ctx, guest, uuid.New(), write); !errors.Is(err, domain.ErrProjectNotFound) {
			t.Fatalf("write=%v on a folder that is not there: %v", write, err)
		}
	}
	listed, err := svc.ListFor(ctx, guest, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, p := range listed {
		names = append(names, p.Name)
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"Edit", "View"}) {
		t.Fatalf("listed %v", names)
	}
	rights, err := svc.Rights(ctx, guest, listed)
	if err != nil {
		t.Fatal(err)
	}
	for i, p := range listed {
		if rights[i].CanWrite != (p.Name == "Edit") || rights[i].CanManage {
			t.Errorf("%s: %+v", p.Name, rights[i])
		}
	}
}

func TestAGraphFailureFailsTheCheck(t *testing.T) {
	ctx := context.Background()
	svc, _, ws, _ := setup(t, nil)
	p, _ := svc.Create(ctx, ws, "ann", domain.New{Name: "P"})
	svc.d.Graph = failing{}
	if err := svc.Authorize(ctx, callerIn(ws, "gil", true), uuid.MustParse(p.ID), false); err == nil || errors.Is(err, domain.ErrProjectNotFound) {
		t.Fatalf("got %v, want the graph's error", err)
	}
	if _, err := svc.ListFor(ctx, callerIn(ws, "gil", true), 100, 0); err == nil {
		t.Fatal("a list that could not ask the graph answered")
	}
}

type failing struct{ *graph }

func (failing) Check(context.Context, string, string, string, string) (bool, error) {
	return false, errors.New("fga down")
}

func (failing) ListObjects(context.Context, string, string, string) ([]string, error) {
	return nil, errors.New("fga down")
}
