package service

import (
	"context"
	"maps"
	"slices"
	"testing"
)

func TestAParentWhoseSandboxIsGoneHandsOverWhatItSaved(t *testing.T) {
	store := &taskStore{files: map[string]map[string]string{"parent": {
		"inputs/attachments/a.md": "attachment",
		"inputs/tool-outputs/o1":  "tool output",
		"report.md":               "# report",
		"site/dist/index.html":    "built",
	}}}
	rt := &sandboxes{tasks: map[string]map[string]string{}}
	s := New(Deps{Workspace: store, Runtime: rt, Log: quiet()})

	base, err := s.HandOverFiles(context.Background(), testPrincipal(), "parent", "child")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := rt.tasks["child"], map[string]string{"report.md": "# report", "site/dist/index.html": "built"}; !maps.Equal(got, want) {
		t.Fatalf("child has %v, want %v: its attachments come by import, the platform's own stay", got, want)
	}
	if base["report.md"] != digest([]byte("# report")) || rt.tasks["parent"] != nil {
		t.Fatalf("base %v, parent sandbox %v: handing over must not start the parent's sandbox", base, rt.tasks["parent"])
	}
}

func TestASubtaskWhoseSandboxIsGoneDeliversWhatItSaved(t *testing.T) {
	store := &taskStore{files: map[string]map[string]string{"child": {
		"inputs/brief.md": "brief", "outputs/estimate.json": "v2", "draft.md": "first draft",
	}}}
	rt := &sandboxes{tasks: map[string]map[string]string{"parent": {"inputs/brief.md": "brief", "outputs/estimate.json": "v1"}}}
	s := New(Deps{Workspace: store, Runtime: rt, Log: quiet()})
	base := map[string]string{"inputs/brief.md": digest([]byte("brief")), "outputs/estimate.json": digest([]byte("v1"))}

	files, err := s.DeliverFiles(context.Background(), testPrincipal(), "child", "parent", base)
	if err != nil {
		t.Fatal(err)
	}
	if want := []DeliveredFile{{Path: "draft.md"}, {Path: "outputs/estimate.json"}}; !slices.Equal(files, want) {
		t.Fatalf("delivered %v, want %v: what the subtask's sandbox saved when it went", files, want)
	}
	if rt.tasks["parent"]["outputs/estimate.json"] != "v2" || rt.tasks["child"] != nil {
		t.Fatalf("parent %v, child sandbox %v: delivery must not start the subtask's sandbox", rt.tasks["parent"], rt.tasks["child"])
	}
}

func TestDeliveryToAParentWithNoSandboxWritesIntoItsFiles(t *testing.T) {
	store := &taskStore{files: map[string]map[string]string{"parent": {"outputs/estimate.json": "v1"}}}
	rt := &sandboxes{tasks: map[string]map[string]string{"child": {"outputs/estimate.json": "v2", "notes.md": "n"}}}
	s := New(Deps{Workspace: store, Runtime: rt, Log: quiet()})

	files, err := s.DeliverFiles(context.Background(), testPrincipal(), "child", "parent", map[string]string{"outputs/estimate.json": digest([]byte("v1"))})
	if err != nil {
		t.Fatal(err)
	}
	if want := []DeliveredFile{{Path: "notes.md"}, {Path: "outputs/estimate.json"}}; !slices.Equal(files, want) {
		t.Fatalf("delivered %v, want %v", files, want)
	}
	if rt.tasks["parent"] != nil {
		t.Fatal("delivery started a sandbox for a parent that has none")
	}
	if store.files["parent"]["outputs/estimate.json"] != "v2" || store.files["parent"]["notes.md"] != "n" {
		t.Fatalf("parent's files %v: a sandbox started for it later is hydrated from them", store.files["parent"])
	}
}
