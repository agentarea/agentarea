package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	catalogapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/catalog/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
)

const goodApp = "name: Suppliers\nabout: Who supplies what\ntables:\n  suppliers: { title: Suppliers, fields: {} }\n"

// appOf is an app of app.yaml and one page.
func appOf(manifest, index string) AppFiles {
	return AppFiles{Files: map[string]string{AppManifestFile: manifest, AppIndexFile: index}}
}

// appRuntimeFake answers as mcp-apps-runtime does: the build tools, and the
// app's own tools once a version is published. Files whose screen says
// "broken" are refused.
type appRuntimeFake struct {
	mu       sync.Mutex
	versions int
	calls    []string
	tokens   []string
}

func (a *appRuntimeFake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		return
	}
	var req struct {
		ID     *int64 `json:"id"`
		Method string `json:"method"`
		Params struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		} `json:"params"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.ID == nil {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	out := map[string]any{"jsonrpc": "2.0", "id": req.ID}
	switch req.Method {
	case "initialize":
		out["result"] = map[string]any{"protocolVersion": "2025-11-25", "capabilities": map[string]any{"tools": map[string]any{}},
			"serverInfo": map[string]any{"name": "app"}}
	case "tools/list":
		tools := []any{}
		if a.versions > 0 {
			tools = append(tools, map[string]any{"name": "open", "inputSchema": map[string]any{"type": "object"}})
		}
		out["result"] = map[string]any{"tools": tools}
	case "tools/call":
		a.calls = append(a.calls, req.Params.Name)
		a.tokens = append(a.tokens, r.Header.Get(ContextHeader))
		if screen, _ := req.Params.Arguments["screen_html"].(string); strings.Contains(screen, "broken") {
			out["result"] = map[string]any{"isError": true, "content": []any{map[string]any{"type": "text", "text": "screen.html: broken"}}}
			break
		}
		if req.Params.Name == appToolPublish {
			a.versions++
		}
		out["result"] = map[string]any{"content": []any{}, "structuredContent": map[string]any{"version": a.versions}}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

func newAppFixture(t *testing.T) (*instFixture, *appRuntimeFake) {
	t.Helper()
	f, _ := newVerifyFixture(t, http.DefaultTransport)
	fake := &appRuntimeFake{}
	f.svc.d.Runtime = gwRuntime{h: fake}
	return f, fake
}

func (f *instFixture) instanceCount(t *testing.T) int {
	t.Helper()
	q, done, err := f.pools.Global().Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	var n int
	if err := q.QueryRow(context.Background(), `SELECT count(*) FROM connections WHERE workspace_id = $1`, f.c.Workspace.ID()).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestPublishAppMakesAConnectionAndThenItsVersions(t *testing.T) {
	f, fake := newAppFixture(t)
	ctx := context.Background()
	app, err := f.svc.PublishApp(ctx, f.c, nil, appOf(goodApp, "<p>1</p>"))
	if err != nil {
		t.Fatal(err)
	}
	if app.Name != "Suppliers" || app.Version != 1 {
		t.Fatalf("app %+v", app)
	}
	id := uuid.MustParse(app.ID)
	inst, err := f.svc.instanceIn(ctx, f.c.Workspace, id)
	if err != nil {
		t.Fatal(err)
	}
	if got := transportSpec(f.specs.specs[inst.ServerSpecID], inst)["image"]; got != domain.AppImage || inst.Verification.Status != domain.VerifySucceeded {
		t.Fatalf("image %v, verification %+v", got, inst.Verification)
	}
	for _, key := range []string{domain.StorageSpecKey, domain.ContextSpecKey} {
		if on, _ := inst.JSONSpec[key].(map[string]any); on["enabled"] != true {
			t.Fatalf("%s is not on: %v", key, inst.JSONSpec)
		}
	}
	claims := jwt.MapClaims{}
	if _, err := jwt.ParseWithClaims(fake.tokens[0], claims, func(*jwt.Token) (any, error) {
		return []byte(DerivedContextKey(testGatewaySecret, app.ID)), nil
	}, jwt.WithAudience(app.ID)); err != nil {
		t.Fatal(err)
	}
	if claims["manage"] != true || claims["user_id"] != "owner" || claims["tool"] != appToolPublish {
		t.Fatalf("claims %v", claims)
	}
	if again, err := f.svc.PublishApp(ctx, f.c, &id, appOf(goodApp, "<p>2</p>")); err != nil || again.ID != app.ID || again.Version != 2 {
		t.Fatalf("second publish %+v, %v", again, err)
	}
	if n := f.instanceCount(t); n != 1 {
		t.Fatalf("%d connections after two publishes", n)
	}
}

func TestRefusedFilesLeaveNoAppBehind(t *testing.T) {
	f, _ := newAppFixture(t)
	_, err := f.svc.PublishApp(context.Background(), f.c, nil, appOf(goodApp, "<p>broken</p>"))
	var inv *domain.Invalid
	if !errors.As(err, &inv) || inv.Msg != "screen.html: broken" {
		t.Fatalf("err = %v", err)
	}
	if n := f.instanceCount(t); n != 0 {
		t.Fatalf("%d connections left", n)
	}
	if len(f.specs.specs) != 0 {
		t.Fatalf("servers left: %v", f.specs.specs)
	}
	if _, err := f.svc.PublishApp(context.Background(), f.c, nil, appOf("description: x\n", "<p></p>")); !errors.As(err, &inv) {
		t.Fatalf("an app without a name: %v", err)
	}
}

// The files decide what everyone who opens the app sees and runs, so using it
// is not enough to read or change them.
func TestAppFilesNeedTheRightToEdit(t *testing.T) {
	f, fake := newAppFixture(t)
	ctx := context.Background()
	app, err := f.svc.PublishApp(ctx, f.c, nil, appOf(goodApp, "<p></p>"))
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.MustParse(app.ID)
	before := len(fake.calls)
	f.graph.denied = map[string]bool{app.ID: true}
	for name, call := range map[string]func() error{
		"publish": func() error {
			_, err := f.svc.PublishApp(ctx, f.c, &id, appOf(goodApp, "<p></p>"))
			return err
		},
		"use version": func() error { _, err := f.svc.UseAppVersion(ctx, f.c, id, 1); return err },
		"source":      func() error { _, err := f.svc.AppSource(ctx, f.c, id); return err },
		"versions":    func() error { _, err := f.svc.AppVersions(ctx, f.c, id); return err },
	} {
		if err := call(); err == nil {
			t.Errorf("%s allowed", name)
		}
	}
	if len(fake.calls) != before {
		t.Fatalf("the runtime was called: %v", fake.calls[before:])
	}
}

func TestOnlyAnAppHasFiles(t *testing.T) {
	f, fake := newAppFixture(t)
	ctx := context.Background()
	specID := f.spec(t, catalogapi.MCPSpec{Name: "fs", Cmd: []any{"npx", "fs"}})
	v, err := f.svc.CreateInstance(ctx, f.c, InstanceCreate{Name: "fs", ServerSpecID: specID, JSONSpec: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.AppSource(ctx, f.c, uuid.MustParse(v.Instance.ID)); !errors.Is(err, ErrNotAnApp) {
		t.Fatalf("err = %v", err)
	}
	if len(fake.calls) != 0 {
		t.Fatalf("another server was asked for files: %v", fake.calls)
	}
}

// subjectGraph refuses every check of the subjects in refuse.
type subjectGraph struct {
	*recGraph
	refuse map[string]bool
}

func (g subjectGraph) Check(ctx context.Context, subject, relation, objectType, id string) (bool, error) {
	if g.refuse[subject] {
		return false, nil
	}
	return g.recGraph.Check(ctx, subject, relation, objectType, id)
}

func (g subjectGraph) BatchCheck(ctx context.Context, items []authz.CheckItem) ([]bool, error) {
	out := make([]bool, len(items))
	for i, it := range items {
		out[i], _ = g.Check(ctx, it.Subject, it.Relation, it.ObjectType, it.ObjectID)
	}
	return out, nil
}

// Anyone who may run an agent speaks through it, so an app it builds belongs
// to the person it built it for, and it edits the app only for people who may.
func TestAnAppAnAgentBuildsBelongsToThePerson(t *testing.T) {
	f, fake := newAppFixture(t)
	ctx := context.Background()
	refuse := map[string]bool{}
	f.svc.d.Graph = subjectGraph{f.graph, refuse}
	f.svc.perms = authz.NewPermissions(f.svc.d.Graph, f.svc.d.Log)
	agent := f.c
	agentID := uuid.NewString()
	agent.Subject = &authn.Subject{Kind: authn.SubjectAgent, ID: agentID}
	app, err := f.svc.PublishApp(ctx, agent, nil, appOf(goodApp, "<p></p>"))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]string{}
	for _, w := range f.graph.writes {
		if w.Object == authz.ObjectRef(authz.TypeResource, app.ID) {
			got[w.User] = append(got[w.User], w.Relation)
		}
	}
	if want := authz.OwnerRelations(); !slices.Equal(got[f.c.GraphSubject()], want) {
		t.Errorf("the person holds %v, want %v", got[f.c.GraphSubject()], want)
	}
	if want := []string{authz.RelReader, authz.RelWriter}; !slices.Equal(got[agent.GraphSubject()], want) {
		t.Errorf("the agent holds %v, want %v", got[agent.GraphSubject()], want)
	}
	id := uuid.MustParse(app.ID)
	if _, err := f.svc.PublishApp(ctx, agent, &id, appOf(goodApp, "<p></p>")); err != nil {
		t.Fatalf("the agent's next version: %v", err)
	}
	before := len(fake.calls)
	refuse["User:stranger"] = true
	agent.UserID = "stranger"
	if _, err := f.svc.AppSource(ctx, agent, id); !errors.Is(err, errCannotEditMCP) || len(fake.calls) != before {
		t.Fatalf("a stranger read the app's files through the agent: %v", err)
	}
}
