package app

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/config"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	ksecrets "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/secrets"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections"
	identitydomain "github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/projects"
	sandboxapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
	clusterauthn "github.com/agentarea/agentarea/agentarea-platform/internal/profiles/cluster/authn"
	authnstore "github.com/agentarea/agentarea/agentarea-platform/internal/profiles/cluster/authn/store"
	"github.com/agentarea/agentarea/agentarea-platform/internal/profiles/cluster/authz/graphtest"
	"github.com/agentarea/agentarea/agentarea-platform/internal/profiles/cluster/secrets"
	clusterstore "github.com/agentarea/agentarea/agentarea-platform/internal/profiles/cluster/store"
	"github.com/agentarea/agentarea/agentarea-platform/internal/serve"
)

// countingGraph counts what the modules ask of the graph beyond the gate's own
// batch check of the root project.
type countingGraph struct {
	authz.Graph
	mu            sync.Mutex
	checks, lists int
}

func (g *countingGraph) Check(ctx context.Context, subject, relation, objectType, objectID string) (bool, error) {
	g.mu.Lock()
	g.checks++
	g.mu.Unlock()
	return g.Graph.Check(ctx, subject, relation, objectType, objectID)
}

func (g *countingGraph) ListObjects(ctx context.Context, subject, relation, objectType string) ([]string, error) {
	g.mu.Lock()
	g.lists++
	g.mu.Unlock()
	return g.Graph.ListObjects(ctx, subject, relation, objectType)
}

func (g *countingGraph) asked() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.checks + g.lists
}

// memFiles is the workspace file store the folder routes read and write.
type memFiles struct {
	mu    sync.Mutex
	files map[string]string
}

func (f *memFiles) PlanUploads(_ context.Context, _ scope.Workspace, _ string, entries []sandboxapi.UploadEntry) ([]sandboxapi.PlannedUpload, error) {
	out := make([]sandboxapi.PlannedUpload, len(entries))
	for i, e := range entries {
		url, method := "https://files.test/"+e.Path, http.MethodPut
		out[i] = sandboxapi.PlannedUpload{Path: e.Path, Status: "upload", UploadURL: &url, Method: &method}
	}
	return out, nil
}

func (f *memFiles) List(_ context.Context, _ scope.Workspace, prefix string) ([]sandboxapi.FileInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []sandboxapi.FileInfo
	for p, body := range f.files {
		if strings.HasPrefix(p, prefix) {
			out = append(out, sandboxapi.FileInfo{Path: p, Size: int64(len(body))})
		}
	}
	return out, nil
}

func (f *memFiles) Get(_ context.Context, _ scope.Workspace, path string) (sandboxapi.File, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	body, ok := f.files[path]
	if !ok {
		return sandboxapi.File{}, sandboxapi.ErrFileNotFound
	}
	return sandboxapi.File{Data: []byte(body), ContentType: "text/plain"}, nil
}

func (f *memFiles) Exists(ctx context.Context, ws scope.Workspace, path string) (bool, error) {
	_, err := f.Get(ctx, ws, path)
	return err == nil, nil
}

func (f *memFiles) Delete(_ context.Context, _ scope.Workspace, _, path string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.files, path)
	return nil
}

func (f *memFiles) Archive(_ context.Context, _ scope.Workspace, _, path string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	body, ok := f.files[path]
	if !ok {
		return "", sandboxapi.ErrFileNotFound
	}
	delete(f.files, path)
	f.files[".trash/t/"+path] = body
	return ".trash/t/" + path, nil
}

func (f *memFiles) Head(context.Context, scope.Workspace, string) (sandboxapi.ObjectHead, bool, error) {
	return sandboxapi.ObjectHead{}, false, nil
}

func (f *memFiles) CreateDirectory(_ context.Context, _ scope.Workspace, _, path string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.files[path+"/"] = ""
	return path + "/", nil
}

func (f *memFiles) DownloadHeaders(string, string) http.Header { return http.Header{} }

func (f *memFiles) has(path string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.files[path]
	return ok
}

// access is a workspace served by the built router over a real database and
// graph, behind the real gate: "owner" owns it, anyone else comes by an invitation.
type access struct {
	t     *testing.T
	d     db.Database
	graph *countingGraph
	raw   authz.Graph
	gate  *clusterauthn.Gate
	m     *moduleSet
	mux   *chi.Mux
	h     http.Handler
	files *memFiles
	key   *ecdsa.PrivateKey
	ws    scope.Workspace
}

const (
	accessIssuer   = "http://kratos.test:4433"
	accessAudience = "agentarea-api"
)

func newAccess(t *testing.T) *access { return newAccessWith(t, func(*coreDeps) {}) }

// newAccessWith is newAccess over dependencies the test changed.
func newAccessWith(t *testing.T, change func(*coreDeps)) *access {
	t.Helper()
	ctx := context.Background()
	d, dbc := pulseDBConfig(t)
	g, _ := graphtest.Open(t)
	a := &access{t: t, d: d, raw: g, graph: &countingGraph{Graph: g}, files: &memFiles{files: map[string]string{}}}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	a.key = key
	pt, err := key.PublicKey.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	b64 := base64.RawURLEncoding.EncodeToString
	jwks, _ := json.Marshal(map[string]any{"keys": []any{map[string]any{"kty": "EC", "crv": "P-256", "kid": "k1", "x": b64(pt[1:33]), "y": b64(pt[33:])}}})
	primary, err := clusterstore.OpenPrimary(ctx, dbc)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(primary.Close)
	a.gate, err = clusterauthn.New(clusterauthn.Config{JWKSB64: string(jwks), Issuer: accessIssuer, Audience: accessAudience, APIURL: "https://api.test", HydraURL: "http://127.0.0.1:9"},
		clusterauthn.Deps{Store: authnstore.New(primary.Querier()), Graph: a.graph, Log: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	f, err := secrets.NewFactory(ksecrets.Config{Backend: ksecrets.BackendDatabase, EncryptionKey: "48pCGWLB98XVpxnYbIedmj9j43n2SXLAu8oCQePXx1g="}, http.DefaultClient)
	if err != nil {
		t.Fatal(err)
	}
	people := knownPeople{}
	for _, u := range []string{"owner", "guest", "member", "other"} {
		email, name := u+"@example.test", strings.ToUpper(u[:1])+u[1:]
		people[u] = identitydomain.Identity{UserID: u, Email: &email, DisplayName: &name}
	}
	deps := coreDeps{DB: d, Graph: a.graph, Secrets: f, Outbound: testOutbound(t),
		APIURL: "https://api.test", Lookup: mapLookup(nil), Connections: connections.LoadConfig(config.New(mapLookup(nil))),
		Directory: people, Log: slog.New(slog.DiscardHandler), Redis: redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})}
	change(&deps)
	a.m = buildModules(newEdge(a.gate, authz.Admins{}), deps)
	a.m.projects = projects.New(projects.Deps{DB: d, Agents: a.m.agents.Lookup(), Connections: a.m.connections.Lookup(), Graph: a.graph,
		Files: a.files, APIURL: "https://api.test", Workspace: a.m.edge.Workspace})
	l := config.FromMap(nil)
	asm, err := serve.Assemble(serve.LoadConfig(l), serve.Options{}, slog.New(slog.DiscardHandler), append(a.m.http(), slashRedirect())...)
	if err != nil {
		t.Fatal(err)
	}
	a.h, a.mux = asm.Handler, asm.Mux.Chi().(*chi.Mux)
	if a.ws, err = scope.NewWorkspace(uuid.NewString(), "acme"); err != nil {
		t.Fatal(err)
	}
	a.exec(`INSERT INTO workspaces (id, name, owner_user_id, slug) VALUES ($1, 'Acme', 'owner', 'acme')`, a.ws.ID())
	if err := authz.SeedWorkspace(ctx, a.raw, a.ws.ID(), "owner"); err != nil {
		t.Fatal(err)
	}
	return a
}

func (a *access) exec(sql string, args ...any) {
	a.t.Helper()
	if err := a.d.Global().Write(context.Background(), func(ctx context.Context, q db.Querier) error {
		_, err := q.Exec(ctx, sql, args...)
		return err
	}); err != nil {
		a.t.Fatalf("%v\n%s", err, sql)
	}
}

func (a *access) count(sql string, args ...any) int {
	a.t.Helper()
	var n int
	if err := a.d.Global().Write(context.Background(), func(ctx context.Context, q db.Querier) error {
		return q.QueryRow(ctx, sql, args...).Scan(&n)
	}); err != nil {
		a.t.Fatal(err)
	}
	return n
}

// session is a Kratos session token of the user.
func (a *access) session(user string) string {
	a.t.Helper()
	now := time.Now().Unix()
	claims := map[string]any{"sub": user, "aud": accessAudience, "iss": accessIssuer, "iat": now - 10, "exp": now + 600, "email": user + "@example.test"}
	h, _ := json.Marshal(map[string]any{"alg": "ES256", "kid": "k1", "typ": "JWT"})
	c, _ := json.Marshal(claims)
	in := base64.RawURLEncoding.EncodeToString(h) + "." + base64.RawURLEncoding.EncodeToString(c)
	digest := sha256.Sum256([]byte(in))
	r, s, err := ecdsa.Sign(rand.Reader, a.key, digest[:])
	if err != nil {
		a.t.Fatal(err)
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return in + "." + base64.RawURLEncoding.EncodeToString(sig)
}

// apiKey is a key of the user for the workspace.
func (a *access) apiKey(user string) string {
	a.t.Helper()
	token, prefix, hash, err := authn.NewAPIKey()
	if err != nil {
		a.t.Fatal(err)
	}
	a.exec(`INSERT INTO api_keys (id, workspace_id, created_by, name, token_hash, token_prefix) VALUES (gen_random_uuid(), $1, $2, 'key', $3, $4)`, a.ws.ID(), user, hash, prefix)
	return token
}

type reply struct {
	status int
	body   string
}

func (r reply) json() map[string]any {
	var out map[string]any
	_ = json.Unmarshal([]byte(r.body), &out)
	return out
}

func (r reply) list() []map[string]any {
	var out []map[string]any
	_ = json.Unmarshal([]byte(r.body), &out)
	return out
}

func (a *access) call(token, method, path string, body any) reply {
	a.t.Helper()
	var rd io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rd = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, "http://api.test"+path, rd)
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, req)
	return reply{rec.Code, rec.Body.String()}
}

func (a *access) in(path string) string { return "/v1/workspaces/acme" + path }

func (a *access) must(r reply, status int, what string) reply {
	a.t.Helper()
	if r.status != status {
		a.t.Fatalf("%s: %d %s, want %d", what, r.status, r.body, status)
	}
	return r
}

// folder is a folder the owner made, with a file in it.
func (a *access) folder(name string, parent string) string {
	a.t.Helper()
	body := map[string]any{"name": name}
	if parent != "" {
		body["parent_project_id"] = parent
	}
	id := a.must(a.call(a.session("owner"), http.MethodPost, a.in("/projects/"), body), http.StatusCreated, "create "+name).json()["id"].(string)
	a.files.files["projects/"+id+"/a.txt"] = name + " text"
	return id
}

// invite is an open invitation the owner made; it returns its token.
func (a *access) invite(body map[string]any) string {
	a.t.Helper()
	return a.must(a.call(a.session("owner"), http.MethodPost, a.in("/invitations"), body), http.StatusCreated, "invite").json()["token"].(string)
}

func (a *access) join(user string, body map[string]any) {
	a.t.Helper()
	token := a.invite(body)
	a.must(a.call(a.session(user), http.MethodPost, "/v1/invitations/accept", map[string]any{"token": token}), http.StatusOK, user+" accepts")
}

func names(r reply) []string {
	var out []string
	for _, p := range r.list() {
		out = append(out, p["name"].(string))
	}
	slices.Sort(out)
	return out
}

var pathParam = regexp.MustCompile(`\{[a-z_]+\}`)

// decidesItself are the workspace routes the caller does not enter the workspace for: an archived
// one admits nobody, so their service asks the graph about the workspace the path names.
var decidesItself = []string{
	"POST /v1/workspaces/{workspace}/archive",
	"POST /v1/workspaces/{workspace}/restore",
}

// refuseEveryOtherRoute calls every workspace route that is not on the
// per-object table as the user, and wants each one refused: as workspace_scope,
// or by the route itself when it is one of decidesItself.
func (a *access) refuseEveryOtherRoute(token string) {
	a.t.Helper()
	var tried int
	err := chi.Walk(a.mux, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if !strings.HasPrefix(route, "/v1/workspaces/{workspace}/") || isPerObjectRoute(method+" "+route) {
			return nil
		}
		path := strings.ReplaceAll(pathParam.ReplaceAllStringFunc(route, func(p string) string {
			if p == "{workspace}" {
				return "acme"
			}
			return uuid.NewString()
		}), "/*", "/x")
		var body any
		if method != http.MethodGet && method != http.MethodDelete {
			body = map[string]any{}
		}
		r := a.call(token, method, path, body)
		tried++
		atTheDoor := strings.Contains(r.body, `"code":"workspace_scope"`)
		if r.status != http.StatusForbidden || !atTheDoor && !slices.Contains(decidesItself, method+" "+route) {
			a.t.Errorf("%s %s: %d %s", method, route, r.status, r.body)
		}
		return nil
	})
	if err != nil {
		a.t.Fatal(err)
	}
	if tried < 50 {
		a.t.Fatalf("only %d routes were tried", tried)
	}
}

// refusedAtTheOtherDoors is whether the doors that do not check per object
// never admit the user: A2A, the MCP surfaces, the OAuth connect flow and the
// MCP proxy all read AccessibleWorkspaces, which is what the gate resolves here.
func (a *access) refusedAtTheOtherDoors(token string) {
	a.t.Helper()
	ctx := context.Background()
	for _, surface := range []authn.Surface{authn.SurfaceAPI, authn.SurfaceMCP} {
		p, err := a.gate.Optional(ctx, token, surface, false)
		if err != nil || p == nil {
			a.t.Fatalf("%s: %v %v", surface, p, err)
		}
		if slices.Contains(p.AccessibleWorkspaces, a.ws.ID()) {
			a.t.Errorf("%s reaches the workspace: %v", surface, p.AccessibleWorkspaces)
		}
		if _, err := a.gate.EnterWorkspace(ctx, *p, "acme"); err == nil {
			a.t.Errorf("%s entered the workspace", surface)
		}
	}
	agent := uuid.NewString()
	a.exec(`INSERT INTO agents (id, name, status, workspace_id, created_by, slug) VALUES ($1, 'Reporter', 'active', $2, 'owner', 'reporter')`, agent, a.ws.ID())
	rpc := map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tasks/get", "params": map[string]any{"id": "x"}}
	if r := a.call(token, http.MethodPost, "/v1/agents/"+agent+"/a2a/rpc", rpc); r.status != http.StatusUnauthorized && r.status != http.StatusForbidden && r.status != http.StatusNotFound {
		a.t.Errorf("A2A: %d %s", r.status, r.body)
	}
}

func TestSelectedFolderViewerReachesOnlyThatFolder(t *testing.T) {
	a := newAccess(t)
	reports := a.folder("Reports", "")
	q1 := a.folder("Q1", reports)
	secret := a.folder("Secret", "")
	a.join("guest", map[string]any{"whole_workspace": false, "grants": []map[string]any{{"project_id": reports, "role": "viewer"}}})
	guest := a.session("guest")

	accessTo := func(token string) any {
		for _, w := range a.must(a.call(token, http.MethodGet, "/v1/workspaces", nil), http.StatusOK, "workspaces").list() {
			if w["slug"] == "acme" {
				return w["access"]
			}
		}
		return nil
	}
	if got := accessTo(guest); got != "selected" {
		t.Fatalf("the guest's access to the workspace is %v", got)
	}
	if got := accessTo(a.session("owner")); got != "all" {
		t.Fatalf("the owner's access %v", got)
	}
	listed := a.must(a.call(guest, http.MethodGet, a.in("/projects/"), nil), http.StatusOK, "list")
	if got := names(listed); !slices.Equal(got, []string{"Q1", "Reports"}) {
		t.Fatalf("lists %v", got)
	}
	for _, p := range listed.list() {
		if p["can_write"] != false || p["can_manage"] != false {
			t.Errorf("%s: %v %v", p["name"], p["can_write"], p["can_manage"])
		}
	}
	a.must(a.call(guest, http.MethodGet, a.in("/projects/"+q1), nil), http.StatusOK, "get the subfolder")
	files := a.must(a.call(guest, http.MethodGet, a.in("/projects/"+reports+"/files"), nil), http.StatusOK, "files")
	if !strings.Contains(files.body, `"path":"a.txt"`) {
		t.Fatalf("files %s", files.body)
	}
	a.must(a.call(guest, http.MethodGet, a.in("/projects/"+reports+"/files/download/a.txt"), nil), http.StatusOK, "download")
	a.must(a.call(guest, http.MethodGet, a.in("/projects/"+q1+"/files/a.txt"), nil), http.StatusOK, "file url in the subfolder")

	upload := map[string]any{"files": []map[string]any{{"path": "b.txt", "sha256": "00"}}}
	a.must(a.call(guest, http.MethodPost, a.in("/projects/"+reports+"/files/upload-urls"), upload), http.StatusForbidden, "upload as a viewer")
	a.must(a.call(guest, http.MethodDelete, a.in("/projects/"+reports+"/files/a.txt"), nil), http.StatusForbidden, "delete as a viewer")
	if !a.files.has("projects/" + reports + "/a.txt") {
		t.Fatal("a viewer deleted a file")
	}
	for _, path := range []string{"", "/files", "/files/a.txt", "/files/download/a.txt"} {
		a.must(a.call(guest, http.MethodGet, a.in("/projects/"+secret+path), nil), http.StatusNotFound, "a folder not shared: "+path)
	}
	a.must(a.call(guest, http.MethodPost, a.in("/projects/"+secret+"/files/upload-urls"), upload), http.StatusNotFound, "upload to a folder not shared")
	a.must(a.call(guest, http.MethodDelete, a.in("/projects/"+secret+"/files/a.txt"), nil), http.StatusNotFound, "delete in a folder not shared")
	a.must(a.call(guest, http.MethodGet, a.in("/projects/"+uuid.NewString()), nil), http.StatusNotFound, "a folder that is not there")

	a.refuseEveryOtherRoute(guest)
	a.refusedAtTheOtherDoors(guest)

	// Their API key reaches no more than their session does.
	key := a.apiKey("guest")
	if got := names(a.must(a.call(key, http.MethodGet, a.in("/projects/"), nil), http.StatusOK, "key list")); !slices.Equal(got, []string{"Q1", "Reports"}) {
		t.Fatalf("the key lists %v", got)
	}
	a.must(a.call(key, http.MethodGet, a.in("/projects/"+secret), nil), http.StatusNotFound, "key on a folder not shared")
	a.must(a.call(key, http.MethodPost, a.in("/projects/"+reports+"/files/upload-urls"), upload), http.StatusForbidden, "key upload as a viewer")
	a.refuseEveryOtherRoute(key)

	members := a.must(a.call(a.session("owner"), http.MethodGet, a.in("/members"), nil), http.StatusOK, "members").list()
	access := map[string]any{}
	for _, m := range members {
		access[m["user_id"].(string)] = m["access"]
	}
	if access["guest"] != "selected" || access["owner"] != "all" {
		t.Fatalf("members' access %v", access)
	}
}

func TestSelectedFolderEditorChangesOnlyThatFolder(t *testing.T) {
	a := newAccess(t)
	reports := a.folder("Reports", "")
	q1 := a.folder("Q1", reports)
	secret := a.folder("Secret", "")
	a.join("guest", map[string]any{"whole_workspace": false, "grants": []map[string]any{{"project_id": reports, "role": "editor"}}})
	guest := a.session("guest")
	upload := map[string]any{"files": []map[string]any{{"path": "b.txt", "sha256": "00"}}}

	for _, folder := range []string{reports, q1} {
		a.must(a.call(guest, http.MethodPost, a.in("/projects/"+folder+"/files/upload-urls"), upload), http.StatusOK, "upload")
		a.must(a.call(guest, http.MethodDelete, a.in("/projects/"+folder+"/files/a.txt"), nil), http.StatusNoContent, "delete")
		if a.files.has("projects/" + folder + "/a.txt") {
			t.Fatalf("the file of %s is still there", folder)
		}
	}
	if got := a.must(a.call(guest, http.MethodGet, a.in("/projects/"+reports), nil), http.StatusOK, "get").json(); got["can_write"] != true || got["can_manage"] != false {
		t.Fatalf("rights %v %v", got["can_write"], got["can_manage"])
	}
	a.must(a.call(guest, http.MethodPost, a.in("/projects/"+secret+"/files/upload-urls"), upload), http.StatusNotFound, "upload elsewhere")
	a.must(a.call(guest, http.MethodDelete, a.in("/projects/"+secret+"/files/a.txt"), nil), http.StatusNotFound, "delete elsewhere")
	if !a.files.has("projects/" + secret + "/a.txt") {
		t.Fatal("an editor of another folder deleted a file")
	}
	a.refuseEveryOtherRoute(guest)
}

func TestAWholeWorkspaceMemberSeesNothingChange(t *testing.T) {
	a := newAccess(t)
	reports := a.folder("Reports", "")
	a.folder("Q1", reports)
	a.folder("Secret", "")
	a.join("member", map[string]any{})
	member := a.session("member")
	before := a.graph.asked()
	listed := a.must(a.call(member, http.MethodGet, a.in("/projects/"), nil), http.StatusOK, "list")
	if got := names(listed); !slices.Equal(got, []string{"Q1", "Reports", "Secret"}) {
		t.Fatalf("lists %v", got)
	}
	a.must(a.call(member, http.MethodGet, a.in("/projects/"+reports), nil), http.StatusOK, "get")
	a.must(a.call(member, http.MethodGet, a.in("/projects/"+reports+"/files"), nil), http.StatusOK, "files")
	a.must(a.call(member, http.MethodPost, a.in("/projects/"+reports+"/files/upload-urls"), map[string]any{"files": []map[string]any{{"path": "b.txt", "sha256": "00"}}}), http.StatusOK, "upload")
	if asked := a.graph.asked() - before; asked != 0 {
		t.Fatalf("the project routes asked the graph %d times for a member who reads the root", asked)
	}
	a.must(a.call(member, http.MethodGet, a.in("/members"), nil), http.StatusOK, "members")
	for _, w := range a.must(a.call(member, http.MethodGet, "/v1/workspaces", nil), http.StatusOK, "workspaces").list() {
		if w["slug"] == "acme" && w["access"] != "all" {
			t.Fatalf("access %v", w["access"])
		}
	}
}

func TestInvitationAccessIsChecked(t *testing.T) {
	a := newAccess(t)
	reports := a.folder("Reports", "")
	owner := a.session("owner")
	invite := func(body map[string]any) reply { return a.call(owner, http.MethodPost, a.in("/invitations"), body) }
	grant := func(id, role string) map[string]any { return map[string]any{"project_id": id, "role": role} }

	a.must(invite(map[string]any{"whole_workspace": false}), http.StatusUnprocessableEntity, "selected access with no folder")
	a.must(invite(map[string]any{"whole_workspace": false, "grants": []map[string]any{grant(reports, "manager")}}), http.StatusUnprocessableEntity, "a manager invited")
	a.must(invite(map[string]any{"whole_workspace": false, "grants": []map[string]any{grant(reports, "viewer"), grant(reports, "editor")}}), http.StatusUnprocessableEntity, "a folder twice")
	a.must(invite(map[string]any{"whole_workspace": false, "grants": []map[string]any{grant(uuid.NewString(), "viewer")}}), http.StatusNotFound, "a folder that is not there")
	a.must(invite(map[string]any{"whole_workspace": false, "grants": []map[string]any{grant("nope", "viewer")}}), http.StatusNotFound, "a folder that is no id")

	// A folder of another workspace is not found, whoever asks.
	other := uuid.NewString()
	a.exec(`INSERT INTO workspaces (id, name, owner_user_id, slug) VALUES ($1, 'Other', 'owner', 'other')`, other)
	foreign := uuid.NewString()
	a.exec(`INSERT INTO projects (id, created_at, updated_at, workspace_id, created_by, name) VALUES ($1, now(), now(), $2, 'owner', 'Foreign')`, foreign, other)
	a.must(invite(map[string]any{"whole_workspace": false, "grants": []map[string]any{grant(foreign, "viewer")}}), http.StatusNotFound, "a folder of another workspace")

	// An invitation may be taken up after its folder is gone: the person joins, with nothing.
	token := a.must(invite(map[string]any{"whole_workspace": false, "grants": []map[string]any{grant(reports, "viewer")}}), http.StatusCreated, "invite").json()["token"].(string)
	a.must(a.call(owner, http.MethodDelete, a.in("/projects/"+reports), nil), http.StatusNoContent, "delete the folder")
	a.must(a.call(a.session("guest"), http.MethodPost, "/v1/invitations/accept", map[string]any{"token": token}), http.StatusOK, "accept")
	if got := names(a.must(a.call(a.session("guest"), http.MethodGet, a.in("/projects/"), nil), http.StatusOK, "list")); len(got) != 0 {
		t.Fatalf("lists %v", got)
	}
}

func (a *access) tuplesOf(project, user string) []string {
	a.t.Helper()
	tuples, err := a.raw.Read(context.Background(), authz.Query{Type: authz.TypeProject, ID: project, User: authz.UserSubject(user)})
	if err != nil {
		a.t.Fatal(err)
	}
	var out []string
	for _, tu := range tuples {
		out = append(out, tu.Relation)
	}
	slices.Sort(out)
	return out
}

func (a *access) audited(action string) int {
	return a.count(`SELECT count(*) FROM audit_events WHERE workspace_id = $1 AND action = $2`, a.ws.ID(), action)
}

func TestFolderPermissions(t *testing.T) {
	a := newAccess(t)
	reports := a.folder("Reports", "")
	q1 := a.folder("Q1", reports)
	secret := a.folder("Secret", "")
	a.join("guest", map[string]any{"whole_workspace": false, "grants": []map[string]any{{"project_id": reports, "role": "viewer"}}})
	a.join("member", map[string]any{})
	owner, guest, member := a.session("owner"), a.session("guest"), a.session("member")
	perms := func(token, folder string) reply {
		return a.call(token, http.MethodGet, a.in("/projects/"+folder+"/permissions"), nil)
	}
	find := func(list []map[string]any, id string, inherited bool) map[string]any {
		for _, p := range list {
			if p["id"] == id && p["inherited"] == inherited {
				return p
			}
		}
		return nil
	}
	fromWorkspace := func(list []map[string]any, id string) map[string]any {
		for _, p := range list {
			if from, ok := p["inherited_from"].(map[string]any); ok && p["id"] == id && from["type"] == "workspace" {
				return p
			}
		}
		return nil
	}

	// The list shows what is direct, what comes from a folder above, and the workspace.
	list := a.must(perms(owner, q1), http.StatusOK, "list").list()
	if p := find(list, "u_owner", false); p == nil || p["role"] != "manager" || p["status"] != "active" {
		t.Fatalf("direct %v", list)
	}
	from := find(list, "u_guest", true)
	if from == nil || from["role"] != "viewer" || from["inherited_from"].(map[string]any)["type"] != "folder" || from["inherited_from"].(map[string]any)["name"] != "Reports" {
		t.Fatalf("from a folder %v", list)
	}
	if p := fromWorkspace(list, "u_owner"); p == nil || p["role"] != "manager" {
		t.Fatalf("the workspace's admin %v", list)
	}
	if p := fromWorkspace(list, "u_member"); p == nil || p["role"] != "viewer" {
		t.Fatalf("a member of the whole workspace %v", list)
	}
	if fromWorkspace(list, "u_guest") != nil {
		t.Fatalf("a person with selected access reads the whole workspace: %v", list)
	}
	if p := find(list, "u_guest", true); p == nil || p["subject"].(map[string]any)["email"] != "guest@example.test" {
		t.Fatalf("subject %v", p)
	}

	// Granting, changing and revoking write exactly the role's tuples.
	post := func(body map[string]any) reply {
		return a.call(owner, http.MethodPost, a.in("/projects/"+secret+"/permissions"), body)
	}
	a.must(post(map[string]any{"subject": map[string]any{"id": "guest"}, "role": "editor"}), http.StatusCreated, "grant")
	if got := a.tuplesOf(secret, "guest"); !slices.Equal(got, []string{"reader", "writer"}) {
		t.Fatalf("editor wrote %v", got)
	}
	a.must(a.call(owner, http.MethodPatch, a.in("/projects/"+secret+"/permissions/u_guest"), map[string]any{"role": "manager"}), http.StatusOK, "change")
	if got := a.tuplesOf(secret, "guest"); !slices.Equal(got, []string{"manager", "reader", "writer"}) {
		t.Fatalf("manager wrote %v", got)
	}
	a.must(a.call(owner, http.MethodPatch, a.in("/projects/"+secret+"/permissions/u_guest"), map[string]any{"role": "viewer"}), http.StatusOK, "change back")
	if got := a.tuplesOf(secret, "guest"); !slices.Equal(got, []string{"reader"}) {
		t.Fatalf("viewer wrote %v", got)
	}
	a.must(a.call(owner, http.MethodPatch, a.in("/projects/"+secret+"/permissions/u_guest"), map[string]any{"role": "owner"}), http.StatusUnprocessableEntity, "a role that is none")
	a.must(a.call(owner, http.MethodDelete, a.in("/projects/"+secret+"/permissions/u_guest"), nil), http.StatusNoContent, "revoke")
	if got := a.tuplesOf(secret, "guest"); len(got) != 0 {
		t.Fatalf("revoke left %v", got)
	}
	a.must(a.call(owner, http.MethodDelete, a.in("/projects/"+secret+"/permissions/u_guest"), nil), http.StatusNotFound, "revoke what is not there")
	a.must(a.call(owner, http.MethodDelete, a.in("/projects/"+q1+"/permissions/u_guest"), nil), http.StatusNotFound, "revoke what is inherited")
	a.must(post(map[string]any{"subject": map[string]any{"id": "stranger"}, "role": "viewer"}), http.StatusNotFound, "a person who is not a member")
	a.must(post(map[string]any{"subject": map[string]any{"id": "guest", "email": "guest@example.test"}, "role": "viewer"}), http.StatusUnprocessableEntity, "id and email together")
	a.must(post(map[string]any{"subject": map[string]any{"email": "member@example.test"}, "role": "viewer"}), http.StatusCreated, "a member by email")
	if got := a.tuplesOf(secret, "member"); !slices.Equal(got, []string{"reader"}) {
		t.Fatalf("by email wrote %v", got)
	}
	for action, want := range map[string]int{"access.grant": 2, "access.update": 2, "access.revoke": 1} {
		if got := a.audited(action); got != want {
			t.Errorf("%s audited %d times, want %d", action, got, want)
		}
	}

	// Who may change them: a manager of the folder; a viewer may not, and does not learn the others exist.
	a.must(perms(guest, reports), http.StatusForbidden, "a viewer lists")
	a.must(perms(guest, secret), http.StatusNotFound, "a person who cannot read the folder lists")
	a.must(perms(member, reports), http.StatusForbidden, "a member who is not its manager lists")
	a.must(a.call(guest, http.MethodPost, a.in("/projects/"+reports+"/permissions"), map[string]any{"subject": map[string]any{"id": "member"}, "role": "manager"}), http.StatusForbidden, "a viewer grants")
	a.must(perms(owner, uuid.NewString()), http.StatusNotFound, "a folder that is not there")
	a.must(a.call(owner, http.MethodPost, a.in("/projects/"+reports+"/permissions"), map[string]any{"subject": map[string]any{"id": "guest"}, "role": "manager"}), http.StatusCreated, "make the guest its manager")
	a.must(perms(guest, reports), http.StatusOK, "a manager of a shared folder lists")
	a.must(a.call(guest, http.MethodPost, a.in("/projects/"+reports+"/permissions"), map[string]any{"subject": map[string]any{"id": "member"}, "role": "editor"}), http.StatusCreated, "a manager grants")
	a.must(perms(guest, secret), http.StatusNotFound, "a manager of one folder on another")

	// Someone not in the workspace gets an invitation that carries the grant.
	invited := a.must(a.call(owner, http.MethodPost, a.in("/projects/"+reports+"/permissions"), map[string]any{"subject": map[string]any{"email": "new@example.test"}, "role": "editor"}), http.StatusAccepted, "invite by email")
	pending := invited.json()
	if pending["status"] != "pending" || pending["role"] != "editor" || !strings.HasPrefix(pending["id"].(string), "i_") || pending["subject"].(map[string]any)["email"] != "new@example.test" {
		t.Fatalf("pending %v", pending)
	}
	if p := find(a.must(perms(owner, reports), http.StatusOK, "list").list(), pending["id"].(string), false); p == nil || p["status"] != "pending" {
		t.Fatalf("the pending entry is not listed")
	}
	a.must(a.call(owner, http.MethodPost, a.in("/projects/"+reports+"/permissions"), map[string]any{"subject": map[string]any{"email": "new2@example.test"}, "role": "manager"}), http.StatusUnprocessableEntity, "a manager invited")
	a.must(a.call(owner, http.MethodPatch, a.in("/projects/"+reports+"/permissions/"+pending["id"].(string)), map[string]any{"role": "viewer"}), http.StatusOK, "change the pending role")
	if p := find(a.must(perms(owner, reports), http.StatusOK, "list").list(), pending["id"].(string), false); p == nil || p["role"] != "viewer" {
		t.Fatalf("the pending role is %v", p)
	}
	a.must(a.call(owner, http.MethodDelete, a.in("/projects/"+reports+"/permissions/"+pending["id"].(string)), nil), http.StatusNoContent, "revoke the pending invitation")
	if p := find(a.must(perms(owner, reports), http.StatusOK, "list").list(), pending["id"].(string), false); p != nil {
		t.Fatalf("the revoked invitation is still listed")
	}
	if n := a.count(`SELECT count(*) FROM workspace_invitations WHERE workspace_id = $1 AND status = 'pending' AND email = 'new@example.test'`, a.ws.ID()); n != 0 {
		t.Fatalf("%d invitations are still pending", n)
	}
}

func TestRemovingAFolderOnlyMemberLeavesNoFolderTuples(t *testing.T) {
	a := newAccess(t)
	reports := a.folder("Reports", "")
	q1 := a.folder("Q1", reports)
	a.join("guest", map[string]any{"whole_workspace": false, "grants": []map[string]any{{"project_id": reports, "role": "editor"}}})
	a.join("other", map[string]any{"whole_workspace": false, "grants": []map[string]any{{"project_id": reports, "role": "viewer"}}})
	// The same person holds a folder of another workspace, which a removal here leaves alone.
	elsewhere := uuid.NewString()
	a.exec(`INSERT INTO workspaces (id, name, owner_user_id, slug) VALUES ($1, 'Elsewhere', 'someone', 'elsewhere')`, elsewhere)
	if err := authz.SeedWorkspace(context.Background(), a.raw, elsewhere, "someone"); err != nil {
		t.Fatal(err)
	}
	folder := uuid.NewString()
	if err := authz.SeedProject(context.Background(), a.raw, folder, elsewhere, nil, "User:someone"); err != nil {
		t.Fatal(err)
	}
	if err := authz.SetFolderRole(context.Background(), a.raw, folder, "User:guest", authz.FolderEditor); err != nil {
		t.Fatal(err)
	}
	if got := a.tuplesOf(reports, "guest"); !slices.Equal(got, []string{"reader", "writer"}) {
		t.Fatalf("before: %v", got)
	}

	a.must(a.call(a.session("owner"), http.MethodDelete, a.in("/members/guest?work=keep"), nil), http.StatusNoContent, "remove")
	for _, p := range []string{reports, q1} {
		if got := a.tuplesOf(p, "guest"); len(got) != 0 {
			t.Errorf("tuples of the removed member left on %s: %v", p, got)
		}
	}
	if got := a.tuplesOf(folder, "guest"); !slices.Equal(got, []string{"reader", "writer"}) {
		t.Errorf("their folder in another workspace: %v", got)
	}
	if got := a.tuplesOf(reports, "other"); !slices.Equal(got, []string{"reader"}) {
		t.Errorf("another member's tuples: %v", got)
	}
	a.must(a.call(a.session("guest"), http.MethodGet, a.in("/projects/"+reports), nil), http.StatusForbidden, "the removed member reads")

	// Invited back, they start with nothing.
	a.join("guest", map[string]any{"whole_workspace": false, "grants": []map[string]any{{"project_id": q1, "role": "viewer"}}})
	if got := names(a.must(a.call(a.session("guest"), http.MethodGet, a.in("/projects/"), nil), http.StatusOK, "list")); !slices.Equal(got, []string{"Q1"}) {
		t.Fatalf("lists %v", got)
	}
}

func TestFolderObjectsMigrationRecordsExistingProjects(t *testing.T) {
	a := newAccess(t)
	ctx := context.Background()
	if err := authz.GrantWorkspaceMembership(ctx, a.raw, a.ws.ID(), "ann"); err != nil {
		t.Fatal(err)
	}
	top, sub, left := uuid.NewString(), uuid.NewString(), uuid.NewString()
	for _, p := range []struct{ id, by, parent string }{{top, "ann", ""}, {sub, "ann", top}, {left, "gone", ""}} {
		if p.parent == "" {
			a.exec(`INSERT INTO projects (id, created_at, updated_at, workspace_id, created_by, name) VALUES ($1::uuid, now(), now(), $2, $3, 'p')`, p.id, a.ws.ID(), p.by)
		} else {
			a.exec(`INSERT INTO projects (id, created_at, updated_at, workspace_id, created_by, name, parent_project_id) VALUES ($1::uuid, now(), now(), $2, $3, 'p', $4::uuid)`, p.id, a.ws.ID(), p.by, p.parent)
		}
	}
	step := projects.FolderObjects(slog.New(slog.DiscardHandler))
	if err := authz.CheckMigrations(graphMigrations(nil)); err != nil || !slices.ContainsFunc(graphMigrations(nil), func(m authz.GraphMigration) bool { return m.ID == step.ID }) {
		t.Fatalf("the step is not registered in order: %v", err)
	}
	provider := func(context.Context) (authz.Graph, error) { return a.raw, nil }
	for range 2 {
		if err := a.d.Global().Write(ctx, func(ctx context.Context, q db.Querier) error { return step.Apply(ctx, q, provider) }); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		project, user, relation string
		want                    bool
	}{
		{top, "ann", authz.CanManage, true},
		{sub, "ann", authz.CanWrite, true},
		{top, "owner", authz.CanManage, true},
		{sub, "owner", authz.CanRead, true},
		{left, "gone", authz.CanRead, false},
		{left, "owner", authz.CanManage, true},
		{sub, "ann", authz.CanRead, true},
	} {
		got, err := a.raw.Check(ctx, authz.UserSubject(c.user), c.relation, authz.TypeProject, c.project)
		if err != nil || got != c.want {
			t.Errorf("%s %s on %s = %v %v, want %v", c.user, c.relation, c.project, got, err, c.want)
		}
	}
	if got := a.tuplesOf(left, "gone"); len(got) != 0 {
		t.Errorf("a creator who left holds %v", got)
	}
	parents, err := a.raw.Read(ctx, authz.Query{Type: authz.TypeProject, ID: sub, Relation: authz.RelParent})
	if err != nil || len(parents) != 1 || parents[0].User != "project:"+top {
		t.Errorf("the subfolder's parent %v %v", parents, err)
	}
}
