package service

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/domain"
)

func agentActor() api.Actor {
	agent, task := "agent-1", taskID
	return api.Actor{UserID: "u1", ActorType: domain.ActorAgent, AgentID: &agent, TaskID: &task}
}

func TestAnAgentSavesATaskFileIntoAProjectAndCannotOverwriteAChangedOne(t *testing.T) {
	f := newFixture(t, Deps{})
	ctx := context.Background()
	tw, w := f.svc.TaskWorkspace(), f.svc.OrgWrites()
	if err := tw.PutFiles(ctx, wsID, taskID, []api.WorkspaceFile{{Path: "inputs/tool-outputs/c1/video.mp4", Data: []byte("v1")}}, api.WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	save := func(base string) (api.SavedFile, error) {
		return w.SaveFromTask(ctx, wsID, agentActor(), api.SaveFromTask{
			TaskID: taskID, From: "inputs/tool-outputs/c1/video.mp4", Path: "projects/p1/raw/video.mp4", BaseVersion: base,
		})
	}
	saved, err := save("")
	if err != nil || saved.Action != domain.ActionCreated || saved.Version != sha("v1") || saved.Size != 2 {
		t.Fatalf("first save = %+v %v", saved, err)
	}
	if data, _, err := f.svc.Artifacts().Get(ctx, wsID, "projects/p1/raw/video.mp4"); err != nil || string(data) != "v1" {
		t.Fatalf("project file = %q %v", data, err)
	}
	var conflict *api.VersionConflict
	if _, err := save(""); !errors.As(err, &conflict) || conflict.Current != sha("v1") || !strings.Contains(conflict.ChangedBy, "agent agent-1 in task "+taskID) {
		t.Fatalf("saving over an existing file without its version = %v", err)
	}
	f.put(t, "projects/p1/raw/video.mp4", "edited by a person")
	if _, err := save(sha("v1")); !errors.As(err, &conflict) || conflict.Current != sha("edited by a person") {
		t.Fatalf("saving over a file changed since it was read = %v", err)
	}
	if saved, err := save(sha("edited by a person")); err != nil || saved.Action != domain.ActionModified {
		t.Fatalf("saving with the current version = %+v %v", saved, err)
	}
	if len(f.events.locks) != 4 {
		t.Fatalf("locks = %v, want one per save", f.events.locks)
	}
	evs := f.events.evs[wsID+"|projects/p1/raw/video.mp4"]
	last := evs[len(evs)-1]
	if last.ActorType != domain.ActorAgent || *last.AgentID != "agent-1" || *last.TaskID != taskID || last.CreatedBy != "u1" {
		t.Fatalf("event = %+v", last)
	}
}

func TestAnAgentSavesAFileItMadeInItsSandbox(t *testing.T) {
	m := newFakeManager(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("path") != "wiki/index.md" {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"detail":"Sandbox file not found"}`))
			return
		}
		_, _ = w.Write([]byte("# Wiki"))
	})
	f := newFixture(t, Deps{Manager: Manager{URL: m.srv.URL, FileSecret: strings.Repeat("s", 32)}})
	ctx := context.Background()
	w := f.svc.OrgWrites()
	saved, err := w.SaveFromTask(ctx, wsID, agentActor(), api.SaveFromTask{TaskID: taskID, From: "wiki/index.md", Path: "projects/p1/wiki/index.md"})
	if err != nil || saved.Version != sha("# Wiki") {
		t.Fatalf("save = %+v %v", saved, err)
	}
	if data, _, err := f.svc.Artifacts().Get(ctx, wsID, "projects/p1/wiki/index.md"); err != nil || string(data) != "# Wiki" {
		t.Fatalf("project file = %q %v", data, err)
	}
	for info, err := range f.store.List(ctx, "workspaces/"+wsID+"/staging/") {
		t.Fatalf("staged copy left behind: %v %v", info.Key, err)
	}
	if _, err := w.SaveFromTask(ctx, wsID, agentActor(), api.SaveFromTask{TaskID: taskID, From: "missing.md", Path: "x.md"}); !errors.Is(err, api.ErrFileNotFound) {
		t.Fatalf("missing source = %v", err)
	}
	for _, reserved := range []string{"tasks/other/x", ".trash/x", "../x"} {
		if _, err := w.SaveFromTask(ctx, wsID, agentActor(), api.SaveFromTask{TaskID: taskID, From: "wiki/index.md", Path: reserved}); err == nil {
			t.Fatalf("saving to %s was allowed", reserved)
		}
	}
}

func TestAReplacedVersionStaysInTheHistoryAndComesBack(t *testing.T) {
	f := newFixture(t, Deps{})
	ctx := context.Background()
	f.put(t, "competitors.md", "Acme")
	if err := f.svc.TaskWorkspace().PutFiles(ctx, wsID, taskID, []api.WorkspaceFile{{Path: "c.md", Data: []byte("Acme, Bolt")}}, api.WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.OrgWrites().SaveFromTask(ctx, wsID, agentActor(), api.SaveFromTask{TaskID: taskID, From: "c.md", Path: "competitors.md",
		BaseVersion: sha("Acme"), Reason: "Bolt launched, https://bolt.example"}); err != nil {
		t.Fatal(err)
	}
	history := func(path string) []domain.ArtifactEvent {
		t.Helper()
		_, evs, err := f.svc.History(ctx, f.ws, path)
		if err != nil {
			t.Fatal(err)
		}
		return evs
	}
	saved := history("competitors.md")[0]
	if saved.Reason == nil || *saved.Reason != "Bolt launched, https://bolt.example" || saved.PreviousPath == nil {
		t.Fatalf("event = %+v", saved)
	}
	version := *saved.PreviousPath

	if _, err := f.svc.Move(ctx, f.ws, user1, "competitors.md", "market/rivals.md"); err != nil {
		t.Fatal(err)
	}
	r, err := f.svc.Restore(ctx, f.ws, user1, version)
	if err != nil || r.Path != "market/rivals.md" {
		t.Fatalf("restore = %+v %v, want the file where it is now", r, err)
	}
	if data, _, err := f.svc.Artifacts().Get(ctx, wsID, "market/rivals.md"); err != nil || string(data) != "Acme" {
		t.Fatalf("restored = %q %v", data, err)
	}
	evs := history("market/rivals.md")
	if evs[0].Action != domain.ActionRestored || evs[0].PreviousPath == nil {
		t.Fatalf("restore event = %+v, want the replaced version kept", evs[0])
	}
	for _, e := range evs {
		if e.PreviousPath != nil && *e.PreviousPath == version {
			t.Fatalf("history still offers a version that was moved back: %+v", e)
		}
	}
	if _, err := f.svc.Restore(ctx, f.ws, user1, *evs[0].PreviousPath); err != nil {
		t.Fatalf("undoing the restore: %v", err)
	}
	if data, _, err := f.svc.Artifacts().Get(ctx, wsID, "market/rivals.md"); err != nil || string(data) != "Acme, Bolt" {
		t.Fatalf("undone = %q %v", data, err)
	}
}

func TestAPersonsUploadKeepsTheVersionBeforeTheirSitting(t *testing.T) {
	f := newFixture(t, Deps{})
	ctx := context.Background()
	f.put(t, "a.md", "by an agent")
	for _, text := range []string{"draft", "draft two"} {
		if _, err := f.svc.PlanUploads(ctx, f.ws, user1, []api.UploadEntry{{Path: "a.md", SHA256: sha(text)}}); err != nil {
			t.Fatal(err)
		}
	}
	_, evs, err := f.svc.History(ctx, f.ws, "a.md")
	if err != nil || len(evs) != 2 || evs[1].PreviousPath == nil || evs[0].PreviousPath != nil {
		t.Fatalf("history = %+v %v, want one version for one sitting", evs, err)
	}
	if data, _, err := f.svc.Artifacts().Get(ctx, wsID, *evs[1].PreviousPath); err != nil || string(data) != "by an agent" {
		t.Fatalf("kept = %q %v", data, err)
	}
}

func TestABundleFileNeverReplacesTheWorkspacesOwn(t *testing.T) {
	f := newFixture(t, Deps{})
	ctx := context.Background()
	c := authn.Caller{Principal: authn.Principal{UserID: user1}, Workspace: f.ws}
	files := f.svc.BundleFiles()
	if made, err := files.CreateFile(ctx, c, "competitors/acme.md", "seed"); err != nil || !made {
		t.Fatalf("create = %v %v", made, err)
	}
	if made, err := files.CreateFile(ctx, c, "competitors/acme.md", "seed 2"); err != nil || made {
		t.Fatalf("second create = %v %v", made, err)
	}
	if data, _, err := f.svc.Artifacts().Get(ctx, wsID, "competitors/acme.md"); err != nil || string(data) != "seed" {
		t.Fatalf("file = %q %v", data, err)
	}
	if err := files.DeleteFile(ctx, c, "competitors/acme.md", "other"); err != nil {
		t.Fatal(err)
	}
	if ok, err := files.FileExists(ctx, c, "competitors/acme.md"); err != nil || !ok {
		t.Fatalf("a file edited since was deleted: %v %v", ok, err)
	}
	if err := files.DeleteFile(ctx, c, "competitors/acme.md", "seed"); err != nil {
		t.Fatal(err)
	}
	if ok, err := files.FileExists(ctx, c, "competitors/acme.md"); err != nil || ok {
		t.Fatalf("file left = %v %v", ok, err)
	}
	for _, p := range []string{"projects/p1/a.md", "tasks/a", "apps/x/a", "../a"} {
		if files.FileProblem(p) == "" {
			t.Errorf("%s was allowed", p)
		}
	}
}

func TestAnEditAfterARenameOrARestoreKeepsWhatItReplaces(t *testing.T) {
	f := newFixture(t, Deps{})
	ctx := context.Background()
	f.put(t, "a.md", "by an agent")
	edit := func(path, text string) string {
		t.Helper()
		if _, err := f.svc.PlanUploads(ctx, f.ws, user1, []api.UploadEntry{{Path: path, SHA256: sha(text)}}); err != nil {
			t.Fatal(err)
		}
		f.put(t, path, text)
		_, evs, err := f.svc.History(ctx, f.ws, path)
		if err != nil || evs[0].PreviousPath == nil {
			t.Fatalf("event = %+v %v, want the replaced version", evs[0], err)
		}
		return *evs[0].PreviousPath
	}
	if _, err := f.svc.Move(ctx, f.ws, user1, "a.md", "b.md"); err != nil {
		t.Fatal(err)
	}
	version := edit("b.md", "typed")
	if _, err := f.svc.Restore(ctx, f.ws, user1, version); err != nil {
		t.Fatal(err)
	}
	version = edit("b.md", "typed again")
	if data, _, err := f.svc.Artifacts().Get(ctx, wsID, version); err != nil || string(data) != "by an agent" {
		t.Fatalf("kept = %q %v", data, err)
	}
}
