package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"
	"time"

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

func TestPlatformFilesStreamAFileButNoTasks(t *testing.T) {
	f := newFixture(t, Deps{})
	ctx := context.Background()
	pf := f.svc.PlatformFiles()
	f.put(t, "projects/p/v.mp4", "BYTES")
	if err := f.svc.TaskWorkspace().PutFiles(ctx, wsID, taskID, []api.WorkspaceFile{{Path: "out/a.txt", Data: []byte("A")}}, api.WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	file, err := pf.OpenFile(ctx, f.ws, "projects/p/v.mp4")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Body.Close() }()
	if data, err := io.ReadAll(file.Body); err != nil || string(data) != "BYTES" || file.Size != 5 {
		t.Fatalf("read %q of %d bytes, %v", data, file.Size, err)
	}
	for _, p := range []string{"tasks/" + taskID + "/workspace/out/a.txt", "projects/p/none"} {
		if _, err := pf.OpenFile(ctx, f.ws, p); !errors.Is(err, api.ErrFileNotFound) {
			t.Fatalf("%s: %v", p, err)
		}
	}
}

func TestAVerifyingBodyHoldsBackTheEndOfAWrongObject(t *testing.T) {
	good := sha256.Sum256([]byte("BYTES"))
	fail := errors.New("wrong")
	for _, c := range []struct {
		name, stored, want string
		size               int64
		err                error
	}{
		{"sound", "BYTES", hex.EncodeToString(good[:]), 5, nil},
		{"no digest", "BYTES", "", 5, nil},
		{"changed", "BYTEZ", hex.EncodeToString(good[:]), 5, fail},
		{"short", "BYT", "", 5, fail},
	} {
		body := verifying(io.NopCloser(iotest.OneByteReader(strings.NewReader(c.stored))), c.size, c.want, fail)
		got, err := io.ReadAll(body)
		if !errors.Is(err, c.err) || (c.err != nil && int64(len(got)) >= c.size) || (c.err == nil && string(got) != c.stored) {
			t.Errorf("%s: read %q, %v", c.name, got, err)
		}
	}
}

func TestAStagedUploadIsItsOwnersAndLastsADay(t *testing.T) {
	f := newFixture(t, Deps{})
	ctx := context.Background()
	pf := f.svc.PlatformFiles()
	sum := sha256.Sum256([]byte("BYTES"))
	digest := hex.EncodeToString(sum[:])
	up, err := pf.StageUpload(ctx, f.ws, "u1", "../clips/v.mp4", digest, "")
	if err != nil || up.URL == "" || !strings.HasSuffix(up.ID, "/v.mp4") {
		t.Fatalf("staged %+v %v", up, err)
	}
	stored, err := stagedPath("u1", up.ID)
	if err != nil {
		t.Fatal(err)
	}
	f.put(t, stored, "BYTES")
	file, err := pf.OpenStaged(ctx, f.ws, "u1", up.ID)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(file.Body)
	_ = file.Body.Close()
	if err != nil || string(data) != "BYTES" {
		t.Fatalf("read %q %v", data, err)
	}
	if _, err := pf.OpenStaged(ctx, f.ws, "u2", up.ID); !errors.Is(err, api.ErrFileNotFound) {
		t.Fatalf("someone else's upload: %v", err)
	}
	for _, id := range []string{"", "v.mp4", "../../x/v.mp4", strings.Repeat("a", 32) + "/../v.mp4", strings.Repeat("a", 32) + "/a/v.mp4"} {
		if _, err := pf.OpenStaged(ctx, f.ws, "u1", id); !errors.Is(err, api.ErrInvalidPath) {
			t.Fatalf("id %q: %v", id, err)
		}
	}
	if _, err := pf.StageUpload(ctx, f.ws, "u1", "v.mp4", "nope", ""); !errors.Is(err, api.ErrInvalidPath) {
		t.Fatalf("a wrong digest: %v", err)
	}
	listed, err := pf.ListFiles(ctx, f.ws, "", 100)
	if err != nil || len(listed) != 0 {
		t.Fatalf("the workspace's files show %+v %v", listed, err)
	}
	for _, c := range []struct {
		after time.Duration
		kept  bool
	}{{23 * time.Hour, true}, {25 * time.Hour, false}} {
		info, err := f.store.Stat(ctx, "workspaces/"+wsID+"/"+stored)
		if err != nil {
			t.Fatal(err)
		}
		f.svc.d.Now = func() time.Time { return info.LastModified.Add(c.after) }
		if _, err := pf.StageUpload(ctx, f.ws, "u2", "x", digest, ""); err != nil {
			t.Fatal(err)
		}
		if _, err := pf.OpenStaged(ctx, f.ws, "u1", up.ID); (err == nil) != c.kept {
			t.Fatalf("opened after %s: %v", c.after, err)
		}
		if ok, err := f.svc.Artifacts().Exists(ctx, wsID, stored); ok != c.kept || err != nil {
			t.Fatalf("after %s kept = %v %v", c.after, ok, err)
		}
	}
}
