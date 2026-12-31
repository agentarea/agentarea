package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	sandboxapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
)

func contextInvocation(method string, args map[string]any) ToolInvocation {
	return ToolInvocation{Principal: Principal{WorkspaceID: "ws-1", AgentID: "agent-1"}, ToolName: "context_" + method, Args: args,
		Binding: api.ToolBinding{Source: "code", Code: &api.CodeBinding{Namespace: contextToolset, Method: method}}}
}

func TestContextToolsReadOwnWorkspaceOnly(t *testing.T) {
	store := newMemBlob()
	store.m["workspaces/ws-1/brand/voice.md"] = []byte("Calm.")
	store.m["workspaces/ws-1/brand/logo.txt"] = []byte("AA")
	store.m["workspaces/ws-2/secret.md"] = []byte("other tenant")
	store.m["workspaces/ws-1/bin.dat"] = []byte{0xff, 0xfe}
	tools := contextTools{store: store, graph: everyInvoke{}}
	ctx := context.Background()

	out, _ := tools.Call(ctx, contextInvocation("list_org_files", map[string]any{"prefix": "brand/"}))
	if out.Result != "brand/logo.txt\nbrand/voice.md" {
		t.Fatalf("list: %q", out.Result)
	}
	if out, _ := tools.Call(ctx, contextInvocation("read_org_file", map[string]any{"path": "brand/voice.md"})); out.Result != "Calm." || !out.Success {
		t.Fatalf("read: %+v", out)
	}
	for path, want := range map[string]string{
		"../ws-2/secret.md": "escapes", "/brand/voice.md": "escapes", "missing.md": "does not exist", "bin.dat": "not UTF-8",
	} {
		out, _ := tools.Call(ctx, contextInvocation("read_org_file", map[string]any{"path": path}))
		if out.Success || !strings.Contains(out.Result, want) {
			t.Fatalf("%s: %+v", path, out)
		}
	}
	empty := contextTools{store: newMemBlob(), graph: everyInvoke{}}
	if out, _ := empty.Call(ctx, contextInvocation("list_org_files", nil)); out.Result != noOrgFiles {
		t.Fatalf("empty: %q", out.Result)
	}
}

func TestContextToolsHideReservedRoots(t *testing.T) {
	store := newMemBlob()
	store.m["workspaces/ws-1/channel/plan.csv"] = []byte("date,title")
	for _, p := range []string{"tasks/t-1/outputs/report.md", "staging/up.bin", "events/e.json", ".trash/old.md"} {
		store.m["workspaces/ws-1/"+p] = []byte("private")
	}
	tools := contextTools{store: store, graph: everyInvoke{}}
	ctx := context.Background()

	if out, _ := tools.Call(ctx, contextInvocation("list_org_files", nil)); out.Result != "channel/plan.csv" {
		t.Fatalf("list: %q", out.Result)
	}
	if out, _ := tools.Call(ctx, contextInvocation("list_org_files", map[string]any{"prefix": "tasks/"})); out.Result != noOrgFiles {
		t.Fatalf("list tasks/: %q", out.Result)
	}
	for _, p := range []string{"tasks/t-1/outputs/report.md", "staging/up.bin", "events/e.json", ".trash/old.md", "./tasks/t-1/outputs/report.md"} {
		out, _ := tools.Call(ctx, contextInvocation("read_org_file", map[string]any{"path": p}))
		if out.Success || !strings.Contains(out.Result, "not in the organization library") {
			t.Fatalf("read %s: %+v", p, out)
		}
	}
}

type recordingWrites struct{ got []sandboxapi.SaveFromTask }

func (r *recordingWrites) SaveFromTask(_ context.Context, ws string, actor sandboxapi.Actor, in sandboxapi.SaveFromTask) (sandboxapi.SavedFile, error) {
	if ws != "ws-1" || *actor.AgentID != "agent-1" || *actor.TaskID != "sub-1" || actor.UserID != "u1" {
		return sandboxapi.SavedFile{}, errors.New("wrong caller")
	}
	r.got = append(r.got, in)
	if in.From == "missing.md" {
		return sandboxapi.SavedFile{}, sandboxapi.ErrFileNotFound
	}
	if in.BaseVersion == "stale" {
		return sandboxapi.SavedFile{}, &sandboxapi.VersionConflict{Path: in.Path, Base: "stale", Current: "abc"}
	}
	return sandboxapi.SavedFile{Path: in.Path, Version: "v", Action: "created", Size: 3}, nil
}

func TestSaveOrgFilesSavesEachFileOfTheRunAndNamesEveryRefusal(t *testing.T) {
	writes := &recordingWrites{}
	tools := contextTools{store: newMemBlob(), writes: writes, graph: everyInvoke{}}
	inv := contextInvocation("save_org_files", map[string]any{"files": []any{
		map[string]any{"from": "/workspace/wiki/index.md", "path": "projects/p1/wiki/index.md"},
		map[string]any{"from": "missing.md", "path": "projects/p1/a.md"},
		map[string]any{"from": "b.md", "path": "projects/p1/b.md", "base_version": "stale"},
	}})
	inv.Principal = Principal{WorkspaceID: "ws-1", UserID: "u1", AgentID: "agent-1"}
	inv.TaskID, inv.RunMetadata = "sub-1", map[string]any{WorkspaceTaskKey: "parent-1"}
	out, _ := tools.Call(context.Background(), inv)
	if out.Success || !strings.HasPrefix(out.Result, "Error: 2 of 3 files not saved") ||
		!strings.Contains(out.Result, "projects/p1/wiki/index.md: created, version v, 3 bytes") ||
		!strings.Contains(out.Result, "projects/p1/a.md: refused: the run has no file missing.md") ||
		!strings.Contains(out.Result, "now at version abc") {
		t.Fatalf("out = %+v", out)
	}
	if writes.got[0].From != "wiki/index.md" || writes.got[0].TaskID != "parent-1" {
		t.Fatalf("first save = %+v", writes.got[0])
	}
	if out, _ := (contextTools{store: newMemBlob(), graph: everyInvoke{}}).Call(context.Background(), inv); out.Success {
		t.Fatalf("without a writer = %+v", out)
	}
}

// fileGraph holds file grants as the graph does, keyed "<relation> <object id>".
type fileGraph struct {
	everyInvoke
	held map[string]bool
	err  error
}

func grantFiles(ws, agent string, grants ...authz.FileGrant) *fileGraph {
	g := &fileGraph{held: map[string]bool{}}
	for _, f := range grants {
		id := agent + " " + authz.FileObjectID(ws, f.Path)
		g.held[authz.CanRead+" "+id] = true
		g.held[authz.CanWrite+" "+id] = f.Write
	}
	return g
}

func (g *fileGraph) BatchCheck(_ context.Context, items []authz.CheckItem) ([]bool, error) {
	if g.err != nil {
		return nil, g.err
	}
	out := make([]bool, len(items))
	for i, it := range items {
		out[i] = it.ObjectType == authz.TypeFile && g.held[it.Relation+" "+strings.TrimPrefix(it.Subject, "Agent:")+" "+it.ObjectID]
	}
	return out, nil
}

func TestAnAgentReachesOnlyTheFilesItWasGranted(t *testing.T) {
	store := newMemBlob()
	for _, p := range []string{"context/product.md", "context/finance.md", "prices/2026/list.md", "pricesecret.md"} {
		store.m["workspaces/ws-1/"+p] = []byte("text of " + p)
	}
	g := grantFiles("ws-1", "agent-1", authz.FileGrant{Path: "context/product.md"}, authz.FileGrant{Path: "prices"})
	tools := contextTools{store: store, graph: g}
	ctx := context.Background()

	if out, err := tools.Call(ctx, contextInvocation("list_org_files", nil)); err != nil || out.Result != "context/product.md\nprices/2026/list.md" {
		t.Fatalf("list: %q %v", out.Result, err)
	}
	for _, p := range []string{"context/product.md", "prices/2026/list.md"} {
		if out, err := tools.Call(ctx, contextInvocation("read_org_file", map[string]any{"path": p})); err != nil || out.Result != "text of "+p {
			t.Fatalf("read %s: %+v %v", p, out, err)
		}
	}
	// A file it may not read and one that does not exist are refused alike.
	for _, p := range []string{"context/finance.md", "pricesecret.md", "context/none.md"} {
		out, err := tools.Call(ctx, contextInvocation("read_org_file", map[string]any{"path": p}))
		if err != nil || out.Success || !strings.Contains(out.Result, "may not read "+p) {
			t.Fatalf("read %s: %+v %v", p, out, err)
		}
	}
	for _, p := range []string{"prices//2026/list.md", "./prices/2026/list.md", "prices/./2026/list.md"} {
		if out, _ := tools.Call(ctx, contextInvocation("read_org_file", map[string]any{"path": p})); out.Success {
			t.Fatalf("read %s: %+v", p, out)
		}
	}
	other := contextInvocation("read_org_file", map[string]any{"path": "context/product.md"})
	other.Principal.AgentID = "agent-2"
	if out, _ := tools.Call(ctx, other); out.Success {
		t.Fatalf("another agent: %+v", out)
	}
}

func TestAnAgentSavesOnlyWhereItMayWrite(t *testing.T) {
	writes := &recordingWrites{}
	g := grantFiles("ws-1", "agent-1", authz.FileGrant{Path: "wiki", Write: true}, authz.FileGrant{Path: "prices"})
	tools := contextTools{store: newMemBlob(), writes: writes, graph: g}
	inv := contextInvocation("save_org_files", map[string]any{"files": []any{
		map[string]any{"from": "a.md", "path": "wiki/a.md"},
		map[string]any{"from": "b.md", "path": "prices/b.md"},
		map[string]any{"from": "c.md", "path": "wiki/../prices/c.md"},
		map[string]any{"from": "d.md", "path": "/wiki/d.md"},
	}})
	inv.Principal.UserID, inv.TaskID = "u1", "sub-1"
	out, err := tools.Call(context.Background(), inv)
	if err != nil || out.Success || !strings.HasPrefix(out.Result, "Error: 3 of 4 files not saved") ||
		!strings.Contains(out.Result, "wiki/a.md: created") || !strings.Contains(out.Result, "prices/b.md: refused: this agent may not save here") {
		t.Fatalf("out = %+v %v", out, err)
	}
	if len(writes.got) != 1 || writes.got[0].Path != "wiki/a.md" {
		t.Fatalf("saved %+v", writes.got)
	}
}

func TestAGraphThatCannotAnswerFailsTheFileCall(t *testing.T) {
	store := newMemBlob()
	store.m["workspaces/ws-1/a.md"] = []byte("a")
	down := errors.New("graph is down")
	tools := contextTools{store: store, writes: &recordingWrites{}, graph: &fileGraph{err: down}}
	for method, args := range map[string]map[string]any{
		"list_org_files": nil, "read_org_file": {"path": "a.md"},
		"save_org_files": {"files": []any{map[string]any{"from": "a.md", "path": "a.md"}}},
	} {
		if out, err := tools.Call(context.Background(), contextInvocation(method, args)); !errors.Is(err, down) {
			t.Fatalf("%s: %+v %v", method, out, err)
		}
	}
	inv := contextInvocation("list_org_files", nil)
	inv.Principal.AgentID = ""
	if _, err := (contextTools{store: store, graph: everyInvoke{}}).Call(context.Background(), inv); err == nil {
		t.Fatal("a run without an agent listed files")
	}
}
