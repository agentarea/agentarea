package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	sandboxapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
)

func contextInvocation(method string, args map[string]any) ToolInvocation {
	return ToolInvocation{Principal: Principal{WorkspaceID: "ws-1"}, ToolName: "context_" + method, Args: args,
		Binding: api.ToolBinding{Source: "code", Code: &api.CodeBinding{Namespace: contextToolset, Method: method}}}
}

func TestContextToolsReadOwnWorkspaceOnly(t *testing.T) {
	store := newMemBlob()
	store.m["workspaces/ws-1/brand/voice.md"] = []byte("Calm.")
	store.m["workspaces/ws-1/brand/logo.txt"] = []byte("AA")
	store.m["workspaces/ws-2/secret.md"] = []byte("other tenant")
	store.m["workspaces/ws-1/bin.dat"] = []byte{0xff, 0xfe}
	tools := contextTools{store: store}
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
	empty := contextTools{store: newMemBlob()}
	if out, _ := empty.Call(ctx, contextInvocation("list_org_files", nil)); out.Result != "No context files found." {
		t.Fatalf("empty: %q", out.Result)
	}
}

func TestContextToolsHideReservedRoots(t *testing.T) {
	store := newMemBlob()
	store.m["workspaces/ws-1/channel/plan.csv"] = []byte("date,title")
	for _, p := range []string{"tasks/t-1/outputs/report.md", "staging/up.bin", "events/e.json", ".trash/old.md"} {
		store.m["workspaces/ws-1/"+p] = []byte("private")
	}
	tools := contextTools{store: store}
	ctx := context.Background()

	if out, _ := tools.Call(ctx, contextInvocation("list_org_files", nil)); out.Result != "channel/plan.csv" {
		t.Fatalf("list: %q", out.Result)
	}
	if out, _ := tools.Call(ctx, contextInvocation("list_org_files", map[string]any{"prefix": "tasks/"})); out.Result != "No context files found." {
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
	tools := contextTools{store: newMemBlob(), writes: writes}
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
	if out, _ := (contextTools{store: newMemBlob()}).Call(context.Background(), inv); out.Success {
		t.Fatalf("without a writer = %+v", out)
	}
}
