package service

import (
	"context"
	"errors"
	"log/slog"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/domain"
	catalogapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/catalog/api"
)

func contextTool(files ...domain.ToolFile) domain.Tool {
	t := domain.Tool{Type: domain.ToolCode, Name: contextToolset}
	if files != nil {
		t.Settings = &domain.Settings{Files: &files}
	}
	return t
}

func reads(p string) domain.ToolFile  { return domain.ToolFile{Path: p, Access: domain.FileRead} }
func writes(p string) domain.ToolFile { return domain.ToolFile{Path: p, Access: domain.FileWrite} }

func fileGrantOf(ws, agent, p string, write bool) authz.Tuple {
	return authz.FileTuple(ws, agent, authz.FileGrant{Path: p, Write: write})
}

func readsWorkspaceAs(subject, ws string) authz.Tuple {
	return authz.Tuple{User: subject, Relation: authz.RelReader, Object: authz.RootProject(ws)}
}

func TestToolFilesRoundTrip(t *testing.T) {
	tool, errs := parse(t, `{"type":"code","name":"agentarea/context","settings":{"files":[{"path":"context/product.md"},{"path":"wiki/","access":"write"}]}}`)
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	if want := contextTool(reads("context/product.md"), writes("wiki/")); !reflect.DeepEqual(tool, want) {
		t.Fatalf("parsed %+v", tool)
	}
	stored, _ := wirejson.Marshal(ToolStored(tool), wirejson.Compact)
	if string(stored) != `{"name":"agentarea/context","type":"code","settings":{"files":[{"path":"context/product.md","access":"read"},{"path":"wiki/","access":"write"}]}}` {
		t.Errorf("stored %s", stored)
	}
	for raw, typ := range map[string]string{
		`{"files":"a.md"}`:                           "list_type",
		`{"files":["a.md"]}`:                         "model_attributes_type",
		`{"files":[{"access":"read"}]}`:              "missing",
		`{"files":[{"path":5}]}`:                     "string_type",
		`{"files":[{"path":"a","access":"manage"}]}`: "literal_error",
	} {
		if _, errs := parse(t, `{"type":"code","name":"agentarea/context","settings":`+raw+`}`); len(errs) != 1 || errs[0].Type != typ {
			t.Errorf("%s: %+v", raw, errs)
		}
	}
}

func TestValidateToolFiles(t *testing.T) {
	ok := []domain.Tool{contextTool(), contextTool(reads("/")), contextTool(reads("context/a.md"), writes("wiki/"), reads("projects/p1"))}
	for _, tool := range ok {
		if err := validateToolFiles([]domain.Tool{tool}); err != nil {
			t.Errorf("%+v: %v", tool.Settings, err)
		}
	}
	other := contextTool(reads("a"))
	other.Name = "agentarea/web"
	for name, tool := range map[string]domain.Tool{
		"another toolset": other, "an empty list": {Type: domain.ToolCode, Name: contextToolset, Settings: &domain.Settings{Files: &[]domain.ToolFile{}}},
		"absolute": contextTool(reads("/context/a.md")), "above": contextTool(reads("../a.md")), "inside out": contextTool(reads("a/../b")),
		"empty": contextTool(reads("")), "dot": contextTool(reads(".")), "double slash": contextTool(reads("a//b")), "backslash": contextTool(reads(`a\b`)),
		"a run's files": contextTool(reads("tasks/t1/a.md")), "twice": contextTool(reads("wiki"), writes("wiki/")),
		"access": contextTool(domain.ToolFile{Path: "a", Access: "manage"}), "long": contextTool(reads(strings.Repeat("a", maxToolFilePath+1))),
	} {
		var invalid *domain.InvalidError
		if err := validateToolFiles([]domain.Tool{tool}); !errors.As(err, &invalid) || invalid.Code != domain.CodeInvalidFiles {
			t.Errorf("%s: %v", name, err)
		}
	}
	var invalid *domain.InvalidError
	if err := validateToolFiles([]domain.Tool{contextTool(reads("a")), contextTool()}); !errors.As(err, &invalid) {
		t.Errorf("the toolset twice: %v", err)
	}
}

func TestFileGrantsFollowTheToolsThatAreOn(t *testing.T) {
	for _, tc := range []struct {
		off  []string
		want []authz.FileGrant
	}{
		{nil, []authz.FileGrant{{Path: "a", Write: true}, {Path: "b"}}},
		{[]string{"list_org_files"}, []authz.FileGrant{{Path: "a", Write: true}, {Path: "b"}}},
		{[]string{"save_org_files"}, []authz.FileGrant{{Path: "a"}, {Path: "b"}}},
		{[]string{"list_org_files", "read_org_file", "save_org_files"}, nil},
	} {
		tool := contextTool(writes("a"), reads("b"))
		tool.Settings.DisabledMethods = &tc.off
		if got := fileGrants([]domain.Tool{tool}); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("without %v: %v", tc.off, got)
		}
	}
}

func TestOnlyAHolderOfAFileMayGiveItToAnAgent(t *testing.T) {
	ctx := context.Background()
	g := newTupleGraph()
	s := New(Deps{Graph: g})
	ws, _ := scope.NewWorkspace(uuid.NewString(), "")
	person := authn.Caller{Principal: authn.Principal{UserID: "u1"}, Workspace: ws}
	maker := uuid.NewString()
	agent := authn.Caller{Principal: authn.Principal{UserID: "u1", Subject: &authn.Subject{Kind: authn.SubjectAgent, ID: maker}}, Workspace: ws}
	refuses := func(c authn.Caller, tools, previous []domain.Tool) {
		t.Helper()
		var denied *PermissionError
		if err := s.requireFiles(ctx, c, tools, previous); !errors.As(err, &denied) {
			t.Fatalf("%+v given by %s: %v", tools[0].Settings, c.GraphSubject(), err)
		}
	}
	allows := func(c authn.Caller, tools, previous []domain.Tool) {
		t.Helper()
		if err := s.requireFiles(ctx, c, tools, previous); err != nil {
			t.Fatalf("%+v given by %s: %v", tools[0].Settings, c.GraphSubject(), err)
		}
	}
	all, one := []domain.Tool{contextTool()}, []domain.Tool{contextTool(reads("context/a.md"))}

	refuses(person, one, nil)
	g.tuples[readsWorkspaceAs("User:u1", ws.ID())] = true
	allows(person, all, nil)

	// The agent reads the workspace as every agent does, and that is not the files.
	g.tuples[readsWorkspaceAs(authz.AgentSubject(maker), ws.ID())] = true
	refuses(agent, one, nil)
	allows(agent, one, one)
	g.tuples[fileGrantOf(ws.ID(), maker, "context", false)] = true
	allows(agent, one, nil)
	refuses(agent, all, nil)
	refuses(agent, []domain.Tool{contextTool(writes("context/a.md"))}, one)
	refuses(agent, []domain.Tool{contextTool(reads("context/a.md"), reads("prices"))}, one)
	g.tuples[fileGrantOf(ws.ID(), maker, "", true)] = true
	allows(agent, []domain.Tool{contextTool(writes("prices"))}, nil)
	allows(agent, all, nil)
}

func TestAFolderSetsTheFilesOnlyWhenItListsThem(t *testing.T) {
	current := []domain.Tool{contextTool(reads("context/a.md"))}
	redeploy := func(files []catalogapi.BundleToolFile) []domain.Tool {
		tool := catalogapi.BundleTool{Type: "code", Name: contextToolset, Files: files}
		return bundleToolsAfter(current, catalogapi.BundleAgentUpdate{Tools: []catalogapi.BundleTool{tool}, ManagedTools: []catalogapi.BundleTool{tool}})
	}
	if got := redeploy(nil); !reflect.DeepEqual(got, current) {
		t.Errorf("a folder that lists none: %+v", got[0].Settings)
	}
	if got := redeploy([]catalogapi.BundleToolFile{{Path: "wiki/", Access: "write"}}); !reflect.DeepEqual(got, []domain.Tool{contextTool(writes("wiki/"))}) {
		t.Errorf("a folder that lists one: %+v", got[0].Settings)
	}
}

func TestAgentFilesMigrationGrantsWhatEachAgentReached(t *testing.T) {
	ctx := context.Background()
	ws := uuid.NewString()
	all, some, none := uuid.NewString(), uuid.NewString(), uuid.NewString()
	raw := func(tools ...domain.Tool) []byte {
		b, err := StoredJSON(tools)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	rows := delegateRows{
		{ID: all, WorkspaceID: ws, Tools: raw(contextTool())},
		{ID: some, WorkspaceID: ws, Tools: raw(contextTool(reads("context/a.md"), writes("wiki/")))},
		{ID: none, WorkspaceID: ws, Tools: raw(domain.Tool{Type: domain.ToolCode, Name: "agentarea/web"})},
	}
	g := newTupleGraph()
	opened := 0
	provider := func(context.Context) (authz.Graph, error) { opened++; return graphOf{g}, nil }
	step := AgentFilesMigration(rows, slog.New(slog.DiscardHandler))
	if err := authz.CheckMigrations([]authz.GraphMigration{step}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := step.Apply(ctx, nil, provider); err != nil {
			t.Fatal(err)
		}
	}
	want := map[authz.Tuple]bool{fileGrantOf(ws, all, "", true): true, fileGrantOf(ws, some, "context/a.md", false): true, fileGrantOf(ws, some, "wiki", true): true}
	if !reflect.DeepEqual(g.tuples, want) || g.writes != 3 {
		t.Fatalf("granted %v in %d writes", g.tuples, g.writes)
	}
	opened = 0
	if err := AgentFilesMigration(rows[2:], slog.New(slog.DiscardHandler)).Apply(ctx, nil, provider); err != nil || opened != 0 {
		t.Fatalf("no agent with files opened the graph %d times: %v", opened, err)
	}
}

// TestAnAgentsFilesAreGrantedAndWithdrawn needs AGENTAREA_DB_TEST_URL.
func TestAnAgentsFilesAreGrantedAndWithdrawn(t *testing.T) {
	ctx := context.Background()
	d := clientOpenDB(t)
	g := newTupleGraph()
	s := New(Deps{DB: d, Graph: g})
	ws, _ := scope.NewWorkspace(uuid.NewString(), "acme")
	c := authn.Caller{Principal: authn.Principal{UserID: "u1"}, Workspace: ws}
	var denied *PermissionError
	in := Create{Name: "Estimator", AgentType: "standard", Tools: []domain.Tool{contextTool(reads("context/product.md"), writes("wiki/"))}}
	if _, err := s.Create(ctx, c, in); !errors.As(err, &denied) {
		t.Fatalf("files given by someone who does not read them: %v", err)
	}
	g.tuples[readsWorkspaceAs("User:u1", ws.ID())] = true
	v, err := s.Create(ctx, c, in)
	if err != nil {
		t.Fatal(err)
	}
	id := v.Agent.ID
	granted := func() map[authz.Tuple]bool {
		out := map[authz.Tuple]bool{}
		g.mu.Lock()
		defer g.mu.Unlock()
		for tp := range g.tuples {
			if strings.HasPrefix(tp.Object, authz.TypeFile+":") {
				out[tp] = true
			}
		}
		return out
	}
	expect := func(when string, want ...authz.Tuple) {
		t.Helper()
		m := map[authz.Tuple]bool{}
		for _, tp := range want {
			m[tp] = true
		}
		if got := granted(); !reflect.DeepEqual(got, m) {
			t.Fatalf("%s: %v, want %v", when, got, m)
		}
	}
	update := func(tools ...domain.Tool) {
		t.Helper()
		if _, err := s.Update(ctx, c, id, Patch{Tools: &tools}); err != nil {
			t.Fatal(err)
		}
	}
	product, wiki := fileGrantOf(ws.ID(), id, "context/product.md", false), fileGrantOf(ws.ID(), id, "wiki", true)
	expect("created", product, wiki)
	update(contextTool())
	expect("an edit that names no files", product, wiki)
	update(contextTool(reads("wiki")))
	expect("narrowed", fileGrantOf(ws.ID(), id, "wiki", false))
	update(contextTool(writes("/")))
	expect("opened", fileGrantOf(ws.ID(), id, "", true))
	if a, _, err := s.load(ctx, ws, uuid.MustParse(id), false); err != nil || strings.Contains(string(a.Tools), "files") {
		t.Fatalf("every file is stored as no list: %s %v", a.Tools, err)
	}
	// What a save that did not finish left behind goes with the next one.
	if err := g.Write(ctx, []authz.Tuple{fileGrantOf(ws.ID(), id, "salaries.md", true)}, nil); err != nil {
		t.Fatal(err)
	}
	update(contextTool(writes("/")))
	expect("saved again", fileGrantOf(ws.ID(), id, "", true))
	update(domain.Tool{Type: domain.ToolCode, Name: "agentarea/web"})
	expect("without the toolset")
	if err := g.Write(ctx, nil, []authz.Tuple{readsWorkspaceAs("User:u1", ws.ID())}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Update(ctx, c, id, Patch{Tools: &[]domain.Tool{contextTool(reads("wiki"))}}); !errors.As(err, &denied) {
		t.Fatalf("an edit by someone who does not read the files: %v", err)
	}
	expect("refused")
	if err := g.Write(ctx, []authz.Tuple{readsWorkspaceAs("User:u1", ws.ID())}, nil); err != nil {
		t.Fatal(err)
	}
	update(contextTool())
	expect("with the toolset again", fileGrantOf(ws.ID(), id, "", true))
	stored, _, err := s.load(ctx, ws, uuid.MustParse(id), false)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.unmake(ctx, c, id, toolsFromColumn(stored.Tools)); err != nil {
		t.Fatal(err)
	}
	expect("the agent is gone")
}

// fileGrantsOf are the file tuples g holds for agent id.
func fileGrantsOf(t *testing.T, g *tupleGraph, id string) []authz.Tuple {
	t.Helper()
	held, err := g.Read(context.Background(), authz.Query{Type: authz.TypeFile, User: authz.AgentSubject(id)})
	if err != nil {
		t.Fatal(err)
	}
	return held
}

// fileSetup is a service over a graph that holds tuples, and a caller who reads the workspace.
func fileSetup(t *testing.T, d Deps) (*tupleGraph, *Service, authn.Caller) {
	t.Helper()
	g := newTupleGraph()
	d.DB, d.Graph = clientOpenDB(t), g
	ws, _ := scope.NewWorkspace(uuid.NewString(), "acme")
	g.tuples[readsWorkspaceAs("User:u1", ws.ID())] = true
	return g, New(d), authn.Caller{Principal: authn.Principal{UserID: "u1"}, Workspace: ws}
}

// meanwhileModels runs meanwhile while an edit is being checked.
type meanwhileModels struct {
	llmFakeModels
	meanwhile func()
}

func (m *meanwhileModels) ModelKind(context.Context, scope.Workspace, string) (string, bool, error) {
	m.meanwhile()
	return "chat", true, nil
}

// TestAnEditNeverReopensFilesNarrowedMeanwhile needs AGENTAREA_DB_TEST_URL.
func TestAnEditNeverReopensFilesNarrowedMeanwhile(t *testing.T) {
	ctx := context.Background()
	models := &meanwhileModels{}
	g, s, c := fileSetup(t, Deps{Models: models})
	v, err := s.Create(ctx, c, Create{Name: "Estimator", AgentType: "standard", Tools: []domain.Tool{contextTool()}})
	if err != nil {
		t.Fatal(err)
	}
	id, model := v.Agent.ID, uuid.NewString()
	narrow := func(p string) {
		if _, err := s.Update(ctx, c, id, Patch{Tools: &[]domain.Tool{contextTool(reads(p))}}); err != nil {
			t.Error(err)
		}
	}
	edit := func() error {
		_, err := s.Update(ctx, c, id, Patch{Tools: &[]domain.Tool{contextTool(), {Type: domain.ToolCode, Name: "agentarea/web"}},
			ModelID: Set[string]{Set: true, Value: &model}})
		return err
	}
	checks := 0
	models.meanwhile = func() {
		if checks++; checks == 1 {
			narrow("wiki")
		}
	}
	if err := edit(); err != nil || checks != 2 {
		t.Fatalf("checked %d times: %v", checks, err)
	}
	if got := fileGrantsOf(t, g, id); !reflect.DeepEqual(got, []authz.Tuple{fileGrantOf(c.Workspace.ID(), id, "wiki", false)}) {
		t.Fatalf("holds %v", got)
	}
	a, _, err := s.load(ctx, c.Workspace, uuid.MustParse(id), false)
	if err != nil {
		t.Fatal(err)
	}
	if want := []domain.Tool{contextTool(reads("wiki")), {Type: domain.ToolCode, Name: "agentarea/web"}}; !reflect.DeepEqual(toolsFromColumn(a.Tools), want) {
		t.Fatalf("stored %s", a.Tools)
	}

	models.meanwhile = func() { narrow(uuid.NewString()) }
	if err := edit(); !errors.Is(err, domain.ErrAgentChanged) {
		t.Fatalf("an edit always overtaken: %v", err)
	}
}

// TestInstallGivesTheFilesTheInstallerReads needs AGENTAREA_DB_TEST_URL.
func TestInstallGivesTheFilesTheInstallerReads(t *testing.T) {
	ctx := context.Background()
	g, s, c := fileSetup(t, Deps{})
	item := agentItem("Librarian", `{"instruction":"Keep","tools":[{"type":"code","name":"agentarea/context","settings":{"files":[{"path":"wiki/","access":"write"}]}}]}`)
	x := CatalogAgents{S: s, Items: &agentFakeItems{agents: map[string]catalogapi.CatalogItem{item.ID: item}}, Policy: runFakePolicy{}}
	stranger := c
	stranger.UserID = "u2"
	var denied *PermissionError
	if _, err := x.Install(ctx, stranger, item.ID); !errors.As(err, &denied) {
		t.Fatalf("installed by someone who does not read the files: %v", err)
	}
	id, err := x.Install(ctx, c, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := fileGrantsOf(t, g, id); !reflect.DeepEqual(got, []authz.Tuple{fileGrantOf(c.Workspace.ID(), id, "wiki", true)}) {
		t.Fatalf("holds %v", got)
	}
}

// TestThePlatformAgentReachesEveryFile needs AGENTAREA_DB_TEST_URL.
func TestThePlatformAgentReachesEveryFile(t *testing.T) {
	g, s, c := fileSetup(t, Deps{CodeTools: bundleFakeCodeTools{contextToolset, "agentarea/web"}})
	a, err := s.ensurePlatform(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	if got := fileGrantsOf(t, g, a.ID); !reflect.DeepEqual(got, []authz.Tuple{fileGrantOf(c.Workspace.ID(), a.ID, "", true)}) {
		t.Fatalf("holds %v", got)
	}
}

// TestRestoringAVersionWithEveryFileOpensThem needs AGENTAREA_DB_TEST_URL.
func TestRestoringAVersionWithEveryFileOpensThem(t *testing.T) {
	ctx := context.Background()
	g, s, c := fileSetup(t, Deps{})
	v, err := s.Create(ctx, c, Create{Name: "Estimator", AgentType: "standard", Tools: []domain.Tool{contextTool()}})
	if err != nil {
		t.Fatal(err)
	}
	id := v.Agent.ID
	g.tuples[authz.Tuple{User: "User:u1", Relation: authz.RelWriter, Object: authz.ObjectRef(authz.TypeResource, id)}] = true
	if _, err := s.Update(ctx, c, id, Patch{Tools: &[]domain.Tool{contextTool(reads("wiki"))}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RestoreVersion(ctx, c, id, 1, false); err != nil {
		t.Fatal(err)
	}
	if got := fileGrantsOf(t, g, id); !reflect.DeepEqual(got, []authz.Tuple{fileGrantOf(c.Workspace.ID(), id, "", true)}) {
		t.Fatalf("holds %v", got)
	}
}
