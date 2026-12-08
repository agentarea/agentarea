package service

import (
	"context"
	"errors"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
)

func TestPlatformFilesSeeOnlyWhatTheFilesRoutesServe(t *testing.T) {
	f := newFixture(t, Deps{APIURL: "https://api.test"})
	ctx := context.Background()
	pf := f.svc.PlatformFiles()
	f.put(t, "notes/a.md", "a")
	internal := []string{"tasks/t1/artifacts/art_1/deck.pptx", "staging/s/b.bin", "events/e/payload.json", ".trash/old.txt"}
	for _, p := range internal {
		f.put(t, p, "x")
	}
	if err := f.svc.TaskWorkspace().PutFiles(ctx, wsID, taskID, []api.WorkspaceFile{{Path: "out/a.txt", Data: []byte("A")}}, api.WriteOptions{}); err != nil {
		t.Fatal(err)
	}

	listed, err := pf.ListFiles(ctx, f.ws, "", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || listed[0].Path != "notes/a.md" {
		t.Fatalf("listed = %+v", listed)
	}
	if listed, err = pf.ListFiles(ctx, f.ws, "tasks/", 100); err != nil || len(listed) != 0 {
		t.Fatalf("listed under tasks/ = %+v %v", listed, err)
	}

	for _, p := range internal {
		if ok, err := pf.FileExists(ctx, f.ws, p); ok || err != nil {
			t.Fatalf("%q exists = %v %v", p, ok, err)
		}
		if _, err := pf.ReadFile(ctx, f.ws, p); !errors.Is(err, api.ErrFileNotFound) {
			t.Fatalf("%q read = %v", p, err)
		}
		if _, err := pf.ArchiveFile(ctx, f.ws, p); !errors.Is(err, api.ErrFileNotFound) {
			t.Fatalf("%q delete = %v", p, err)
		}
		if ok, _ := f.svc.Artifacts().Exists(ctx, wsID, p); !ok {
			t.Fatalf("%q was deleted", p)
		}
	}

	served := "tasks/" + taskID + "/workspace/out/a.txt"
	if ok, err := pf.FileExists(ctx, f.ws, served); !ok || err != nil {
		t.Fatalf("task workspace file exists = %v %v", ok, err)
	}
	if data, err := pf.ReadFile(ctx, f.ws, served); err != nil || string(data) != "A" {
		t.Fatalf("task workspace file read = %q %v", data, err)
	}
	if _, err := f.svc.Download(ctx, f.ws, served); err != nil {
		t.Fatalf("the URL handed out for %q does not serve: %v", served, err)
	}
	if _, err := pf.ArchiveFile(ctx, f.ws, served); !errors.Is(err, api.ErrFileNotFound) {
		t.Fatalf("task workspace file delete = %v", err)
	}
}

func TestAToolDeletingAFileMovesItToTheTrash(t *testing.T) {
	f := newFixture(t, Deps{APIURL: "https://api.test"})
	ctx := context.Background()
	pf := f.svc.PlatformFiles()
	f.put(t, "projects/p1/report.md", "draft")

	archived, err := pf.ArchiveFile(ctx, f.ws, "projects/p1/report.md")
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := f.svc.Artifacts().Exists(ctx, wsID, "projects/p1/report.md"); ok {
		t.Fatal("the file is still in place")
	}
	if ok, _ := f.svc.Artifacts().Exists(ctx, wsID, archived); !ok {
		t.Fatalf("nothing at %q", archived)
	}
	restored, err := f.svc.Restore(ctx, f.ws, "user", archived)
	if err != nil {
		t.Fatal(err)
	}
	if data, err := pf.ReadFile(ctx, f.ws, "projects/p1/report.md"); err != nil || string(data) != "draft" {
		t.Fatalf("restored %+v: read %q %v", restored, data, err)
	}
	if _, err := pf.ArchiveFile(ctx, f.ws, "projects/p1/missing.md"); !errors.Is(err, api.ErrFileNotFound) {
		t.Fatalf("missing file = %v", err)
	}
}

func TestDeletingAProjectFileMovesItToTheTrash(t *testing.T) {
	f := newFixture(t, Deps{APIURL: "https://api.test"})
	ctx := context.Background()
	f.put(t, "projects/p1/report.md", "draft")

	archived, err := f.svc.Files().Archive(ctx, f.ws, "user", "projects/p1/report.md")
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := f.svc.Artifacts().Exists(ctx, wsID, archived); !ok {
		t.Fatalf("nothing at %q", archived)
	}
	if ok, _ := f.svc.Artifacts().Exists(ctx, wsID, "projects/p1/report.md"); ok {
		t.Fatal("the file is still in place")
	}
	if _, err := f.svc.Files().Archive(ctx, f.ws, "user", "projects/p1/report.md"); !errors.Is(err, api.ErrFileNotFound) {
		t.Fatalf("second delete = %v", err)
	}
}
