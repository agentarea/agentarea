package service

import (
	"context"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"testing"
	"time"

	sandboxapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
)

// sandboxes is a live sandbox per task: a task with no entry has none. With saved, a sandbox
// started for a task is hydrated with the task's files, as the sandbox manager does.
type sandboxes struct {
	sandboxapi.Runtime
	tasks map[string]map[string]string
	saved *taskStore
}

// ensure is a demand that starts the task's sandbox when it has none.
func (s *sandboxes) ensure(taskID string) {
	if s.tasks[taskID] != nil {
		return
	}
	s.tasks[taskID] = map[string]string{}
	if s.saved != nil {
		maps.Copy(s.tasks[taskID], s.saved.files[taskID])
	}
}

func (s *sandboxes) ReadLiveFile(_ context.Context, _, taskID, path string) ([]byte, bool, error) {
	files, live := s.tasks[taskID]
	if !live {
		return nil, false, nil
	}
	data, ok := files[path]
	if !ok {
		return nil, true, sandboxapi.ErrFileNotFound
	}
	return []byte(data), true, nil
}

// ListLiveFiles takes the prefixes the sandbox manager takes: "" or a normalized relative path.
func (s *sandboxes) ListLiveFiles(_ context.Context, _, taskID, prefix string) ([]string, bool, error) {
	if prefix != "" && (path.Clean(prefix) != prefix || strings.HasPrefix(prefix, "/")) {
		return nil, false, fmt.Errorf("sandbox file list failed: HTTP 502: invalid sandbox path %q", prefix)
	}
	files, live := s.tasks[taskID]
	if !live {
		return nil, false, nil
	}
	var out []string
	for f := range files {
		if strings.HasPrefix(f, prefix) {
			out = append(out, f)
		}
	}
	slices.Sort(out)
	return out, true, nil
}

func (s *sandboxes) ListFiles(ctx context.Context, ws, taskID, prefix string) ([]string, error) {
	s.ensure(taskID)
	out, _, err := s.ListLiveFiles(ctx, ws, taskID, prefix)
	return out, err
}

func (s *sandboxes) ReadFile(_ context.Context, _, taskID, path string) ([]byte, string, error) {
	if s.saved != nil {
		s.ensure(taskID)
	}
	data, ok := s.tasks[taskID][path]
	if !ok {
		return nil, "", sandboxapi.ErrFileNotFound
	}
	return []byte(data), "", nil
}

func (s *sandboxes) PutFile(_ context.Context, _, taskID, path string, data []byte) (sandboxapi.StoredFile, error) {
	s.ensure(taskID)
	s.tasks[taskID][path] = string(data)
	return sandboxapi.StoredFile{Path: path, Size: int64(len(data))}, nil
}

// taskStore is each task's files in object storage: what the platform put there and what a
// sandbox saved when it went.
type taskStore struct {
	sandboxapi.TaskWorkspace
	files  map[string]map[string]string
	writes []string
}

func (w *taskStore) List(_ context.Context, _, taskID, prefix string) ([]string, error) {
	var out []string
	for f := range w.files[taskID] {
		if strings.HasPrefix(f, prefix) {
			out = append(out, f)
		}
	}
	slices.Sort(out)
	return out, nil
}

func (w *taskStore) Get(_ context.Context, _, taskID, path string) ([]byte, string, error) {
	data, ok := w.files[taskID][path]
	if !ok {
		return nil, "", sandboxapi.ErrFileNotFound
	}
	return []byte(data), "", nil
}

func (w *taskStore) PutFiles(_ context.Context, _, taskID string, files []sandboxapi.WorkspaceFile, _ sandboxapi.WriteOptions) error {
	if w.files[taskID] == nil {
		w.files[taskID] = map[string]string{}
	}
	for _, f := range files {
		w.files[taskID][f.Path] = string(f.Data)
		w.writes = append(w.writes, taskID+": "+f.Path)
	}
	return nil
}

func (w *taskStore) ImportPrefix(context.Context, string, string, string, string, sandboxapi.WriteOptions) error {
	return nil
}

func (w *taskStore) DownloadURLs(context.Context, string, string, string, time.Duration) ([]sandboxapi.FileURL, error) {
	return nil, sandboxapi.ErrFileNotFound
}

// imports records the prefixes copied in object storage; attached is what lands in the child's
// inputs/attachments.
type imports struct {
	sandboxapi.TaskWorkspace
	done     []string
	attached map[string]string
}

func (w *imports) DownloadURLs(_ context.Context, _, _, prefix string, _ time.Duration) ([]sandboxapi.FileURL, error) {
	var out []sandboxapi.FileURL
	for f, data := range w.attached {
		if strings.HasPrefix(f, prefix+"/") {
			out = append(out, sandboxapi.FileURL{Path: f, SHA256: digest([]byte(data))})
		}
	}
	if len(out) == 0 {
		return nil, sandboxapi.ErrFileNotFound
	}
	return out, nil
}

func (w *imports) List(context.Context, string, string, string) ([]string, error) { return nil, nil }

func (w *imports) ImportPrefix(_ context.Context, _, taskID, source, target string, _ sandboxapi.WriteOptions) error {
	w.done = append(w.done, taskID+": "+source+" -> "+target)
	return nil
}

func TestASubtaskIsHandedItsParentsFilesButThePlatformsOwn(t *testing.T) {
	rt := &sandboxes{tasks: map[string]map[string]string{"parent": {
		"inputs/files/plan.pdf":         "plan",
		"inputs/skills/smeta/x":         "skill",
		"inputs/tool-outputs/o1":        "tool output",
		"inputs/attachments/a.md":       "attachment",
		"outputs/estimate.json":         "v1",
		"estimate.json":                 "at the root",
		"work/node_modules/left-pad.js": "a package",
	}}}
	ws := &imports{}
	s := New(Deps{Workspace: ws, Runtime: rt, Log: quiet()})

	base, err := s.HandOverFiles(context.Background(), testPrincipal(), "parent", "child")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"inputs/files/plan.pdf": "plan", "inputs/attachments/a.md": "attachment", "outputs/estimate.json": "v1", "estimate.json": "at the root"}
	if got := rt.tasks["child"]; !maps.Equal(got, want) {
		t.Fatalf("child has %v, want %v", got, want)
	}
	if len(base) != 4 || base["estimate.json"] != digest([]byte("at the root")) {
		t.Fatalf("base %v", base)
	}
	if want := []string{"child: tasks/parent/files/inputs/attachments -> inputs/attachments"}; !slices.Equal(ws.done, want) {
		t.Fatalf("imports %v, want %v", ws.done, want)
	}
}

func TestAParentWithNoSandboxHandsOverOnlyItsAttachments(t *testing.T) {
	rt := &sandboxes{tasks: map[string]map[string]string{}}
	s := New(Deps{Workspace: &imports{}, Runtime: rt, Log: quiet()})
	base, err := s.HandOverFiles(context.Background(), testPrincipal(), "parent", "child")
	if err != nil || len(base) != 0 || rt.tasks["child"] != nil {
		t.Fatalf("base %v, child %v, err %v: a parent without a sandbox must not start one for its child", base, rt.tasks["child"], err)
	}
}

func TestSubtasksThatWriteTheSameFileKeepEachOthers(t *testing.T) {
	rt := &sandboxes{tasks: map[string]map[string]string{
		"parent":  {"inputs/a.md": "a"},
		"kitchen": {"outputs/estimate.json": "kitchen", "work/x": "scratch", "node_modules/p.js": "a package"},
		"bath":    {"outputs/estimate.json": "bath"},
		"bedroom": {"outputs/estimate.json": "bedroom"},
	}}
	s := New(Deps{Runtime: rt, Log: quiet()})
	ctx, p := context.Background(), testPrincipal()

	var got [][]DeliveredFile
	for _, child := range []string{"kitchen", "bath", "bedroom"} {
		files, err := s.DeliverFiles(ctx, p, child, "parent", map[string]string{})
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, files)
	}
	want := [][]DeliveredFile{
		{{Path: "outputs/estimate.json"}, {Path: "work/x"}},
		{{Path: "outputs/estimate (2).json", Wanted: "outputs/estimate.json"}},
		{{Path: "outputs/estimate (3).json", Wanted: "outputs/estimate.json"}},
	}
	for i := range want {
		if !slices.Equal(got[i], want[i]) {
			t.Fatalf("delivery %d: %v, want %v", i, got[i], want[i])
		}
	}
	for path, want := range map[string]string{"outputs/estimate.json": "kitchen", "outputs/estimate (2).json": "bath", "outputs/estimate (3).json": "bedroom"} {
		if rt.tasks["parent"][path] != want {
			t.Fatalf("parent %s = %q, want %q", path, rt.tasks["parent"][path], want)
		}
	}
	if rt.tasks["parent"]["work/x"] != "scratch" {
		t.Fatal("a file the subtask made outside outputs/ did not reach its parent")
	}
	if _, leaked := rt.tasks["parent"]["node_modules/p.js"]; leaked {
		t.Fatal("a subtask's package cache reached its parent")
	}
}

func TestASubtaskEditsItsParentsFileInPlace(t *testing.T) {
	base := map[string]string{"outputs/estimate.json": digest([]byte("v1")), "outputs/notes.md": digest([]byte("n"))}
	rt := &sandboxes{tasks: map[string]map[string]string{
		"parent": {"outputs/estimate.json": "v1", "outputs/notes.md": "n"},
		"child":  {"outputs/estimate.json": "v2", "outputs/notes.md": "n"},
	}}
	s := New(Deps{Runtime: rt, Log: quiet()})
	files, err := s.DeliverFiles(context.Background(), testPrincipal(), "child", "parent", base)
	if err != nil {
		t.Fatal(err)
	}
	if want := []DeliveredFile{{Path: "outputs/estimate.json"}}; !slices.Equal(files, want) {
		t.Fatalf("delivered %v, want %v: an untouched file is not delivered", files, want)
	}
	if rt.tasks["parent"]["outputs/estimate.json"] != "v2" {
		t.Fatalf("parent has %q, want the edit", rt.tasks["parent"]["outputs/estimate.json"])
	}
}

func TestAnEditOfAFileASiblingChangedGoesNextToIt(t *testing.T) {
	base := map[string]string{"outputs/estimate.json": digest([]byte("v1"))}
	rt := &sandboxes{tasks: map[string]map[string]string{
		"parent": {"outputs/estimate.json": "the sibling's v2"},
		"child":  {"outputs/estimate.json": "this one's v2"},
	}}
	s := New(Deps{Runtime: rt, Log: quiet()})
	files, err := s.DeliverFiles(context.Background(), testPrincipal(), "child", "parent", base)
	if err != nil {
		t.Fatal(err)
	}
	if want := []DeliveredFile{{Path: "outputs/estimate (2).json", Wanted: "outputs/estimate.json"}}; !slices.Equal(files, want) {
		t.Fatalf("delivered %v, want %v", files, want)
	}
	if rt.tasks["parent"]["outputs/estimate.json"] != "the sibling's v2" {
		t.Fatal("the sibling's edit was overwritten")
	}
}

func TestAFileASubtaskSavedAtItsRootReachesItsParent(t *testing.T) {
	rt := &sandboxes{tasks: map[string]map[string]string{
		"parent": {"inputs/brief.md": "brief"},
		"child":  {"inputs/brief.md": "brief", "памятка.md": "1. Освободить стены"},
	}}
	s := New(Deps{Runtime: rt, Log: quiet()})
	files, err := s.DeliverFiles(context.Background(), testPrincipal(), "child", "parent", map[string]string{"inputs/brief.md": digest([]byte("brief"))})
	if err != nil {
		t.Fatal(err)
	}
	if want := []DeliveredFile{{Path: "памятка.md"}}; !slices.Equal(files, want) {
		t.Fatalf("delivered %v, want %v: the untouched brief stays, the new file comes back", files, want)
	}
	if rt.tasks["parent"]["памятка.md"] != "1. Освободить стены" {
		t.Fatal("the parent did not get the file")
	}
}

func TestASubtasksEditOfAnAttachmentReachesItsParent(t *testing.T) {
	rt := &sandboxes{tasks: map[string]map[string]string{}}
	ws := &imports{attached: map[string]string{"inputs/attachments/estimate.json": "v1", "inputs/attachments/prices.csv": "p"}}
	s := New(Deps{Workspace: ws, Runtime: rt, Log: quiet()})
	ctx, p := context.Background(), testPrincipal()

	base, err := s.HandOverFiles(ctx, p, "parent", "child")
	if err != nil {
		t.Fatal(err)
	}
	rt.tasks["parent"] = map[string]string{"inputs/attachments/estimate.json": "v1", "inputs/attachments/prices.csv": "p"}
	rt.tasks["child"] = map[string]string{"inputs/attachments/estimate.json": "v2", "inputs/attachments/prices.csv": "p"}
	files, err := s.DeliverFiles(ctx, p, "child", "parent", base)
	if err != nil {
		t.Fatal(err)
	}
	if want := []DeliveredFile{{Path: "inputs/attachments/estimate.json"}}; !slices.Equal(files, want) {
		t.Fatalf("delivered %v, want %v: the edited attachment comes back in place, the untouched one stays", files, want)
	}
	if rt.tasks["parent"]["inputs/attachments/estimate.json"] != "v2" {
		t.Fatal("the parent did not get the subtask's edit of its attachment")
	}
}
