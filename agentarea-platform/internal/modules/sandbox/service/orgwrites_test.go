package service

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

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
