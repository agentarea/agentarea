package handlers

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	connectionsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/projects/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/projects/service"
	sandboxapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
)

type fakeDB struct{ db.Database }

func (fakeDB) Read(_ context.Context, ws scope.Workspace) (db.Session, func(), error) {
	return db.NewSession(ws, nil), func() {}, nil
}

func (fakeDB) Write(ctx context.Context, ws scope.Workspace, fn func(context.Context, db.Session) error) error {
	return fn(ctx, db.NewTxSession(ws, nil))
}

type fakeStore struct {
	service.Store
	rows map[uuid.UUID]domain.Project
}

func (f *fakeStore) Create(_ context.Context, s db.Session, id uuid.UUID, by string, n domain.New, _ time.Time) (domain.Project, error) {
	p := domain.Project{ID: id.String(), WorkspaceID: s.Workspace().ID(), CreatedBy: by, Name: n.Name,
		Description: n.Description, Instructions: n.Instructions, ParentProjectID: n.ParentProjectID}
	f.rows[id] = p
	return p, nil
}

func (f *fakeStore) Get(_ context.Context, _ db.Session, id uuid.UUID) (domain.Project, bool, error) {
	p, ok := f.rows[id]
	return p, ok, nil
}

func (f *fakeStore) Delete(_ context.Context, _ db.Session, id uuid.UUID) (bool, error) {
	_, ok := f.rows[id]
	delete(f.rows, id)
	return ok, nil
}

func (f *fakeStore) Links(_ context.Context, _ db.Session, ids []uuid.UUID) (map[string]*domain.Links, error) {
	out := map[string]*domain.Links{}
	for _, id := range ids {
		out[id.String()] = &domain.Links{}
	}
	return out, nil
}

type noLookups struct{}

func (noLookups) AgentExists(context.Context, scope.Workspace, string) (bool, error) {
	return false, nil
}
func (noLookups) SkillExists(context.Context, scope.Workspace, string) (bool, error) {
	return false, nil
}
func (noLookups) MCPInstanceExists(context.Context, scope.Workspace, string) (bool, error) {
	return false, nil
}
func (noLookups) AgentNames(context.Context, scope.Workspace, []string) (map[string]string, error) {
	return nil, nil
}
func (noLookups) SkillNames(context.Context, scope.Workspace, []string) (map[string]string, error) {
	return nil, nil
}
func (noLookups) AgentIDBySlug(context.Context, scope.Workspace, string) (string, bool, error) {
	return "", false, nil
}
func (noLookups) MCPInstanceNames(context.Context, scope.Workspace, []string) (map[string]string, error) {
	return nil, nil
}
func (noLookups) Connections(context.Context, scope.Workspace, []string) (map[string]connectionsapi.ConnectionRef, error) {
	return nil, nil
}

// readGraph answers by sets; a write is accepted and forgotten.
type readGraph struct {
	read, write map[string]bool
	checks      int
}

func (g *readGraph) Check(_ context.Context, _, relation, _, id string) (bool, error) {
	g.checks++
	if relation == authz.CanRead {
		return g.read[id], nil
	}
	return g.write[id] && relation == authz.CanWrite, nil
}

func (g *readGraph) BatchCheck(ctx context.Context, items []authz.CheckItem) ([]bool, error) {
	out := make([]bool, len(items))
	for i, it := range items {
		out[i], _ = g.Check(ctx, it.Subject, it.Relation, it.ObjectType, it.ObjectID)
	}
	return out, nil
}

func (g *readGraph) Read(context.Context, authz.Query) ([]authz.Tuple, error) { return nil, nil }

func (g *readGraph) Write(context.Context, []authz.Tuple, []authz.Tuple) error { return nil }

func (f *fakeStore) List(_ context.Context, _ db.Session, _, _ int32) ([]domain.Project, error) {
	var out []domain.Project
	for _, p := range f.rows {
		out = append(out, p)
	}
	return out, nil
}

func (f *fakeStore) IDs(context.Context, db.Session) ([]uuid.UUID, error) {
	out := make([]uuid.UUID, 0, len(f.rows))
	for id := range f.rows {
		out = append(out, id)
	}
	return out, nil
}

func (f *fakeStore) ListByIDs(_ context.Context, _ db.Session, ids []uuid.UUID, _, _ int32) ([]domain.Project, error) {
	var out []domain.Project
	for _, id := range ids {
		if p, ok := f.rows[id]; ok {
			out = append(out, p)
		}
	}
	return out, nil
}

func server(t *testing.T) *httptest.Server {
	s, _ := serverAs(t, false, &readGraph{})
	return s
}

// serverAs serves the routes to a caller who reads the workspace's root, or
// by folders only, over graph; it returns the rows the store holds.
func serverAs(t *testing.T, folders bool, graph *readGraph) (*httptest.Server, *fakeStore) {
	t.Helper()
	return serverWith(t, folders, graph, nil)
}

func serverWith(t *testing.T, folders bool, graph *readGraph, files sandboxapi.Files) (*httptest.Server, *fakeStore) {
	t.Helper()
	ws, err := scope.NewWorkspace(uuid.NewString(), "acme")
	if err != nil {
		t.Fatal(err)
	}
	p := authn.Principal{UserID: "owner", AccessibleWorkspaces: []string{ws.ID()}}
	if folders {
		p = authn.Principal{UserID: "owner", FolderWorkspaces: []string{ws.ID()}}
	}
	caller := authn.Caller{Principal: p, Workspace: ws}
	admit := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(authn.WithCaller(r.Context(), caller)))
		})
	}
	store := &fakeStore{rows: map[uuid.UUID]domain.Project{}}
	svc := service.New(service.Deps{DB: fakeDB{}, Store: store, Graph: graph, Agents: noLookups{}, Connections: noLookups{}, Files: files})
	errs := httpx.NewErrors("http://api", slog.New(slog.DiscardHandler), MapError)
	r := chi.NewRouter()
	Mount(r, errs, admit, New(svc), true)
	s := httptest.NewServer(r)
	t.Cleanup(s.Close)
	return s, store
}

func call(t *testing.T, s *httptest.Server, method, path, body string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(method, s.URL+"/v1/workspaces/acme"+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(raw)
}

func TestCreateStripsAndRendersInPythonOrder(t *testing.T) {
	s := server(t)
	status, body := call(t, s, http.MethodPost, "/projects/", `{"name":"  Roadmap  ","description":"d"}`)
	if status != http.StatusCreated {
		t.Fatalf("%d %s", status, body)
	}
	var p map[string]any
	if err := json.Unmarshal([]byte(body), &p); err != nil {
		t.Fatal(err)
	}
	prefix := `{"id":"` + p["id"].(string) + `","workspace_id":"` + p["workspace_id"].(string) +
		`","created_by":"owner","name":"Roadmap","description":"d","instructions":null,"parent_project_id":null,"skills":[],"mcp_instances":[],"connections":[],"agents":[],"can_write":true,"can_manage":true,"last_activity_at":null}`
	if body != prefix {
		t.Fatalf("body %s", body)
	}
	status, got := call(t, s, http.MethodGet, "/projects/"+strings.ToUpper(p["id"].(string)), "")
	if status != http.StatusOK || got != body {
		t.Fatalf("read back %d %s", status, got)
	}
}

func TestValidationIsOne422(t *testing.T) {
	s := server(t)
	for _, c := range []struct{ method, path, body, want string }{
		{http.MethodPost, "/projects/", `{"name":"   "}`, `"type":"value_error"`},
		{http.MethodPost, "/projects/", `{"name":"x","color":"red"}`, `"type":"extra_forbidden"`},
		{http.MethodPost, "/projects/", `[]`, `"type":"model_attributes_type"`},
		{http.MethodPost, "/projects/", ``, `"type":"missing"`},
		{http.MethodPatch, "/projects/" + uuid.NewString(), `{"name":null}`, `may be omitted, but not set to null`},
		{http.MethodGet, "/projects/nope", ``, `"type":"uuid_parsing"`},
		{http.MethodGet, "/projects/?limit=0", ``, `"type":"greater_than_equal"`},
		{http.MethodGet, "/projects/?offset=1000000001", ``, `"type":"less_than_equal"`},
	} {
		status, body := call(t, s, c.method, c.path, c.body)
		if status != http.StatusUnprocessableEntity || !strings.Contains(body, c.want) {
			t.Errorf("%s %s %s: %d %s", c.method, c.path, c.body, status, body)
		}
	}
}

func TestMissingProjectIs404HTTPError(t *testing.T) {
	s := server(t)
	status, body := call(t, s, http.MethodGet, "/projects/"+uuid.NewString(), "")
	if status != http.StatusNotFound || !strings.Contains(body, `"detail":"Project not found"`) || !strings.Contains(body, `"code":"http_error"`) {
		t.Fatalf("%d %s", status, body)
	}
	status, body = call(t, s, http.MethodPost, "/projects/"+uuid.NewString()+"/agents", `{"id":"x"}`)
	if status != http.StatusNotFound || !strings.Contains(body, `"detail":"Project not found"`) || !strings.Contains(body, `"code":"not_found"`) {
		t.Fatalf("link to a missing project: %d %s", status, body)
	}
	status, _ = call(t, s, http.MethodDelete, "/projects/"+uuid.NewString(), "")
	if status != http.StatusNotFound {
		t.Fatalf("delete missing: %d", status)
	}
}

func TestAFolderOnlyCallerSeesAndChangesOnlyWhatTheGraphGrants(t *testing.T) {
	viewed, edited, hidden := uuid.New(), uuid.New(), uuid.New()
	graph := &readGraph{
		read:  map[string]bool{viewed.String(): true, edited.String(): true},
		write: map[string]bool{edited.String(): true},
	}
	s, store := serverAs(t, true, graph)
	for id, name := range map[uuid.UUID]string{viewed: "Viewed", edited: "Edited", hidden: "Hidden"} {
		store.rows[id] = domain.Project{ID: id.String(), WorkspaceID: "w", CreatedBy: "ann", Name: name}
	}
	status, body := call(t, s, http.MethodGet, "/projects/", "")
	if status != http.StatusOK || !strings.Contains(body, `"name":"Viewed"`) || !strings.Contains(body, `"name":"Edited"`) || strings.Contains(body, "Hidden") {
		t.Fatalf("list: %d %s", status, body)
	}
	if !strings.Contains(body, `"name":"Viewed","description":null,"instructions":null,"parent_project_id":null,"skills":[],"mcp_instances":[],"connections":[],"agents":[],"can_write":false,"can_manage":false`) ||
		!strings.Contains(body, `"name":"Edited","description":null,"instructions":null,"parent_project_id":null,"skills":[],"mcp_instances":[],"connections":[],"agents":[],"can_write":true,"can_manage":false`) {
		t.Fatalf("rights: %s", body)
	}
	for _, c := range []struct {
		method, path, body string
		status             int
	}{
		{http.MethodGet, "/projects/" + viewed.String(), "", http.StatusOK},
		{http.MethodGet, "/projects/" + hidden.String(), "", http.StatusNotFound},
		{http.MethodGet, "/projects/" + uuid.NewString(), "", http.StatusNotFound},
		{http.MethodPost, "/projects/" + viewed.String() + "/files/upload-urls", `{"files":[{"path":"a.txt","sha256":"x"}]}`, http.StatusForbidden},
		{http.MethodPost, "/projects/" + hidden.String() + "/files/upload-urls", `{"files":[{"path":"a.txt","sha256":"x"}]}`, http.StatusNotFound},
		{http.MethodDelete, "/projects/" + viewed.String() + "/files/a.txt", "", http.StatusForbidden},
		{http.MethodDelete, "/projects/" + hidden.String() + "/files/a.txt", "", http.StatusNotFound},
		{http.MethodGet, "/projects/" + hidden.String() + "/files", "", http.StatusNotFound},
		{http.MethodPost, "/projects/" + viewed.String() + "/files/directories", `{"path":"notes"}`, http.StatusForbidden},
		{http.MethodPost, "/projects/" + hidden.String() + "/files/directories", `{"path":"notes"}`, http.StatusNotFound},
		{http.MethodGet, "/projects/" + hidden.String() + "/files/a.txt", "", http.StatusNotFound},
		{http.MethodGet, "/projects/" + hidden.String() + "/files/download/a.txt", "", http.StatusNotFound},
	} {
		if status, body := call(t, s, c.method, c.path, c.body); status != c.status {
			t.Errorf("%s %s: %d %s, want %d", c.method, c.path, status, body, c.status)
		}
	}
}

func TestARootReaderAsksTheGraphNothing(t *testing.T) {
	graph := &readGraph{}
	s, store := serverAs(t, false, graph)
	id := uuid.New()
	store.rows[id] = domain.Project{ID: id.String(), WorkspaceID: "w", CreatedBy: "ann", Name: "P"}
	for _, path := range []string{"/projects/", "/projects/" + id.String()} {
		if status, body := call(t, s, http.MethodGet, path, ""); status != http.StatusOK {
			t.Fatalf("%s: %d %s", path, status, body)
		}
	}
	if graph.checks != 0 {
		t.Fatalf("%d graph checks", graph.checks)
	}
}

// folderFiles is a file store holding objects by path, folders as their
// "/"-ended markers; what the folder routes do not touch is left unset.
type folderFiles struct {
	sandboxapi.Files
	objects map[string]bool
}

func (f *folderFiles) List(_ context.Context, _ scope.Workspace, prefix string) ([]sandboxapi.FileInfo, error) {
	var out []sandboxapi.FileInfo
	for p := range f.objects {
		if strings.HasPrefix(p, prefix) {
			out = append(out, sandboxapi.FileInfo{Path: p})
		}
	}
	return out, nil
}

func (f *folderFiles) CreateDirectory(_ context.Context, _ scope.Workspace, _, path string) (string, error) {
	dir := path + "/"
	if f.objects[path] || f.objects[dir] {
		return "", sandboxapi.ErrPathTaken
	}
	f.objects[dir] = true
	return dir, nil
}

func TestAFolderMadeInAProjectIsListedUntilRemoved(t *testing.T) {
	id := uuid.New()
	prefix := "projects/" + id.String() + "/"
	files := &folderFiles{objects: map[string]bool{prefix + "a.md": true, prefix + "docs/b.md": true}}
	s, store := serverWith(t, false, &readGraph{}, files)
	store.rows[id] = domain.Project{ID: id.String(), WorkspaceID: "w", CreatedBy: "ann", Name: "P"}

	status, body := call(t, s, http.MethodPost, "/projects/"+id.String()+"/files/directories", `{"path":"/notes/"}`)
	if status != http.StatusCreated || body != `{"path":"notes/"}` {
		t.Fatalf("create: %d %s", status, body)
	}
	if !files.objects[prefix+"notes/"] {
		t.Fatalf("no marker under the project: %v", files.objects)
	}
	status, body = call(t, s, http.MethodGet, "/projects/"+id.String()+"/files", "")
	var listing struct {
		Files       []struct{ Path string }
		Directories []string
	}
	if status != http.StatusOK || json.Unmarshal([]byte(body), &listing) != nil {
		t.Fatalf("list: %d %s", status, body)
	}
	paths := []string{}
	for _, f := range listing.Files {
		paths = append(paths, f.Path)
	}
	if strings.Join(listing.Directories, ",") != "notes/" || len(paths) != 2 || strings.Contains(strings.Join(paths, ","), "notes") {
		t.Fatalf("listing: %s", body)
	}

	status, body = call(t, s, http.MethodPost, "/projects/"+id.String()+"/files/directories", `{"path":"notes"}`)
	if status != http.StatusConflict {
		t.Fatalf("again: %d %s", status, body)
	}
	status, _ = call(t, s, http.MethodPost, "/projects/"+id.String()+"/files/directories", `{"path":"/"}`)
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("root: %d", status)
	}
	status, _ = call(t, s, http.MethodPost, "/projects/"+id.String()+"/files/directories", `{"path":"x","extra":1}`)
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("extra field: %d", status)
	}
}
