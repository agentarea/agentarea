package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/blob"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
)

// timewebLike is a fixture over a store that, like the blob port, has no
// conditional writes at all.
func timewebLike(t *testing.T) (fixture, api.TaskWorkspace) {
	t.Helper()
	f := newFixture(t, Deps{})
	return f, f.svc.TaskWorkspace()
}

func (f fixture) object(t *testing.T, key, data string) {
	t.Helper()
	if err := f.store.Put(context.Background(), key, strings.NewReader(data), int64(len(data)), blob.PutOptions{Metadata: map[string]string{"sha256": sha(data)}}); err != nil {
		t.Fatal(err)
	}
}

func skillPackage(t *testing.T, f fixture, files map[string]string) api.SkillPackage {
	t.Helper()
	pkg := api.SkillPackage{Prefix: "skills/" + wsID + "/packages/" + strings.Repeat("d", 64) + "/"}
	for p, data := range files {
		f.object(t, pkg.Prefix+p, data)
		pkg.Files = append(pkg.Files, api.PackageFile{Path: p, Size: int64(len(data)), SHA256: sha(data)})
	}
	return pkg
}

func TestTaskFilesWorkWithoutConditionalWrites(t *testing.T) {
	f, tw := timewebLike(t)
	ctx := context.Background()
	for _, data := range []string{"first", "second"} {
		if err := tw.PutFiles(ctx, wsID, taskID, []api.WorkspaceFile{{Path: "inputs/tool-outputs/a.txt", Data: []byte(data)}}, api.WriteOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	if data, _, err := tw.Get(ctx, wsID, taskID, "inputs/tool-outputs/a.txt"); err != nil || string(data) != "second" {
		t.Fatalf("rewritten file = %q %v", data, err)
	}
	f.object(t, "workspaces/"+wsID+"/staging/u1/report.pdf", "%PDF")
	if err := tw.AttachObject(ctx, wsID, taskID, "inputs/attachments/report.pdf",
		api.AttachSource{Key: "staging/u1/report.pdf", SHA256: sha("%PDF"), Size: 4, ContentType: "application/pdf"}, api.WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := tw.ReferenceSkill(ctx, wsID, taskID, "estimate-1a2b3c4d", skillPackage(t, f, map[string]string{"SKILL.md": "# estimate"})); err != nil {
		t.Fatal(err)
	}
	f.object(t, "workspaces/"+wsID+"/projects/p1/in.csv", "1,2")
	if err := tw.ImportPrefix(ctx, wsID, taskID, "projects/p1", "inputs/project", api.WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"inputs/attachments/report.pdf", "inputs/skills/estimate-1a2b3c4d/SKILL.md", "inputs/project/in.csv"} {
		if ok, err := tw.Exists(ctx, wsID, taskID, p); !ok || err != nil {
			t.Fatalf("%s: %v %v", p, ok, err)
		}
	}
}

func TestASkillIsReadThroughItsReferenceAndNeverCopied(t *testing.T) {
	f, tw := timewebLike(t)
	ctx := context.Background()
	pkg := skillPackage(t, f, map[string]string{"SKILL.md": "# Смета", "scripts/calc.py": "print(1)"})
	if err := tw.ReferenceSkill(ctx, wsID, taskID, "смета-1a2b3c4d", pkg); err != nil {
		t.Fatal(err)
	}
	data, _, err := tw.Get(ctx, wsID, taskID, "inputs/skills/смета-1a2b3c4d/scripts/calc.py")
	if err != nil || string(data) != "print(1)" {
		t.Fatalf("skill file = %q %v", data, err)
	}
	for info, err := range f.store.List(ctx, "workspaces/"+wsID+"/tasks/"+taskID+"/files/") {
		if err != nil || strings.Contains(info.Key, "skills") {
			t.Fatalf("the skill was copied into the task: %s %v", info.Key, err)
		}
	}
	urls, err := tw.DownloadURLs(ctx, wsID, taskID, "inputs/skills/смета-1a2b3c4d", time.Minute)
	if err != nil || len(urls) != 2 || urls[1].URL != "https://s3.test/"+pkg.Prefix+"scripts/calc.py" || urls[1].SHA256 != sha("print(1)") {
		t.Fatalf("skill urls = %+v %v", urls, err)
	}
	if err := tw.PutFiles(ctx, wsID, taskID, []api.WorkspaceFile{{Path: "inputs/skills/смета-1a2b3c4d/SKILL.md", Data: []byte("x")}}, api.WriteOptions{}); !errors.Is(err, api.ErrWorkspaceInvalid) {
		t.Fatalf("a write under inputs/skills = %v", err)
	}
	f.object(t, pkg.Prefix+"SKILL.md", "# changed under the task")
	if _, _, err := tw.Get(ctx, wsID, taskID, "inputs/skills/смета-1a2b3c4d/SKILL.md"); !errors.Is(err, api.ErrWorkspaceInvalid) {
		t.Fatalf("a package that changed after activation was served: %v", err)
	}
	if _, _, err := tw.Get(ctx, wsID, taskID, "inputs/skills/other-00000000/SKILL.md"); !errors.Is(err, api.ErrFileNotFound) {
		t.Fatalf("a skill never activated = %v", err)
	}
	bad := api.SkillPackage{Prefix: "workspaces/" + wsID + "/", Files: pkg.Files}
	if err := tw.ReferenceSkill(ctx, wsID, taskID, "x-00000000", bad); !errors.Is(err, api.ErrWorkspaceInvalid) {
		t.Fatalf("a reference outside the skills area = %v", err)
	}
}

func TestDownloadURLsSignOnlyTheTasksFiles(t *testing.T) {
	f, tw := timewebLike(t)
	ctx := context.Background()
	if err := tw.PutFiles(ctx, wsID, "task", []api.WorkspaceFile{
		{Path: "inputs/attachments/IMG.MOV", Data: []byte("movie")},
		{Path: "inputs/photos/a.jpg", Data: []byte("a")},
		{Path: "inputs/photos/b.jpg", Data: []byte("b")},
		{Path: "inputs/photosets.txt", Data: []byte("not under the folder")},
	}, api.WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := tw.ReferenceSkill(ctx, wsID, "task", "s-00000000", skillPackage(t, f, map[string]string{"SKILL.md": "s"})); err != nil {
		t.Fatal(err)
	}
	files := "https://s3.test/workspaces/" + wsID + "/tasks/task/files/"
	urls, err := tw.DownloadURLs(ctx, wsID, "task", "inputs/attachments/IMG.MOV", 5*time.Minute)
	if err != nil || len(urls) != 1 || urls[0].Path != "inputs/attachments/IMG.MOV" || urls[0].URL != files+"inputs/attachments/IMG.MOV" ||
		urls[0].SHA256 != sha("movie") || urls[0].Size != 5 {
		t.Fatalf("file: %+v %v", urls, err)
	}
	urls, err = tw.DownloadURLs(ctx, wsID, "task", "inputs/photos/", 5*time.Minute)
	if err != nil || len(urls) != 2 || urls[0].Path != "inputs/photos/a.jpg" || urls[1].URL != files+"inputs/photos/b.jpg" {
		t.Fatalf("folder: %+v %v", urls, err)
	}
	urls, err = tw.DownloadURLs(ctx, wsID, "task", "inputs", 5*time.Minute)
	if err != nil || len(urls) != 5 || urls[4].Path != "inputs/skills/s-00000000/SKILL.md" {
		t.Fatalf("every input: %+v %v", urls, err)
	}
	if _, err := tw.DownloadURLs(ctx, wsID, "task", "inputs/none", time.Minute); !errors.Is(err, api.ErrFileNotFound) {
		t.Fatalf("missing: %v", err)
	}
	if _, err := tw.DownloadURLs(ctx, wsID, "task", "../other/files", time.Minute); err == nil {
		t.Fatal("a path out of the task was signed")
	}
}

func TestImportMirrorsTheProjectAndRereadsOnlyWhatChanged(t *testing.T) {
	f, tw := timewebLike(t)
	ctx := context.Background()
	f.object(t, "workspaces/"+wsID+"/projects/p1/keep.txt", "keep")
	f.object(t, "workspaces/"+wsID+"/projects/p1/edit.txt", "v1")
	f.object(t, "workspaces/"+wsID+"/projects/p1/gone.txt", "gone")
	if err := tw.ImportPrefix(ctx, wsID, taskID, "projects/p1", "inputs/project", api.WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	kept := "workspaces/" + wsID + "/tasks/" + taskID + "/files/inputs/project/keep.txt"
	before, _ := f.store.Stat(ctx, kept)
	f.object(t, "workspaces/"+wsID+"/projects/p1/edit.txt", "v2")
	if err := f.store.Delete(ctx, "workspaces/"+wsID+"/projects/p1/gone.txt"); err != nil {
		t.Fatal(err)
	}
	if err := tw.ImportPrefix(ctx, wsID, taskID, "projects/p1", "inputs/project", api.WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	if after, _ := f.store.Stat(ctx, kept); after.ETag != before.ETag {
		t.Fatal("an unchanged project file was copied again")
	}
	if data, _, err := tw.Get(ctx, wsID, taskID, "inputs/project/edit.txt"); err != nil || string(data) != "v2" {
		t.Fatalf("edited = %q %v", data, err)
	}
	if ok, err := tw.Exists(ctx, wsID, taskID, "inputs/project/gone.txt"); ok || err != nil {
		t.Fatalf("a file removed from the project is still there: %v %v", ok, err)
	}
}

func TestAnImportedFileKeepsItsBytesAndDigest(t *testing.T) {
	f, tw := timewebLike(t)
	ctx := context.Background()
	body := strings.Repeat("project bytes ", 1000)
	f.object(t, "workspaces/"+wsID+"/projects/p1/big.txt", body)
	if err := tw.ImportPrefix(ctx, wsID, taskID, "projects/p1", "inputs/project", api.WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	info, err := f.store.Stat(ctx, "workspaces/"+wsID+"/tasks/"+taskID+"/files/inputs/project/big.txt")
	if err != nil || info.SHA256 != sha(body) || info.Size != int64(len(body)) {
		t.Fatalf("imported %+v, %v", info, err)
	}
}

func TestTaskFileQuotasCountWhatIsAlreadyThere(t *testing.T) {
	f, _ := timewebLike(t)
	ctx := context.Background()
	tw := &Workspaces{Blob: f.store, Bucket: "artifacts", Limits: Limits{MaxFiles: 2, MaxFileBytes: 10, MaxTotalBytes: 12}}
	put := func(p, data string) error {
		return tw.PutFiles(ctx, wsID, taskID, []api.WorkspaceFile{{Path: p, Data: []byte(data)}}, api.WriteOptions{})
	}
	if err := put("a", "123456"); err != nil {
		t.Fatal(err)
	}
	if err := put("a", "1234567890"); err != nil {
		t.Fatalf("replacing a file counted it twice: %v", err)
	}
	if err := put("b", "123"); !errors.Is(err, api.ErrWorkspaceQuota) {
		t.Fatalf("over the total = %v", err)
	}
	if err := put("c", "12345678901"); !errors.Is(err, api.ErrWorkspaceQuota) {
		t.Fatalf("over the file size = %v", err)
	}
}

// A file written from a stream is spooled, not held: its size and sha256
// are known before the store sees it, and one past the file limit is
// refused without being stored.
func TestATaskFileIsWrittenFromAStream(t *testing.T) {
	f, _ := timewebLike(t)
	ctx := context.Background()
	tw := &Workspaces{Blob: f.store, Bucket: "artifacts", Limits: Limits{MaxFiles: 5, MaxFileBytes: 10, MaxTotalBytes: 100}}
	n, err := tw.PutStream(ctx, wsID, taskID, "inputs/tool-outputs/c1/a.zip", strings.NewReader("PK-zip"), "application/zip", api.WriteOptions{})
	if err != nil || n != 6 {
		t.Fatalf("PutStream = %d, %v", n, err)
	}
	data, ct, err := tw.Get(ctx, wsID, taskID, "inputs/tool-outputs/c1/a.zip")
	if err != nil || string(data) != "PK-zip" || ct != "application/zip" {
		t.Fatalf("stored %q %q %v", data, ct, err)
	}
	if d, err := tw.Digest(ctx, wsID, taskID, "inputs/tool-outputs/c1/a.zip"); err != nil || d != sha("PK-zip") {
		t.Fatalf("digest %q %v", d, err)
	}
	if _, err := tw.PutStream(ctx, wsID, taskID, "inputs/big.bin", strings.NewReader("12345678901"), "", api.WriteOptions{}); !errors.Is(err, api.ErrWorkspaceQuota) {
		t.Fatalf("over the file size = %v", err)
	}
	if ok, _ := tw.Exists(ctx, wsID, taskID, "inputs/big.bin"); ok {
		t.Fatal("a refused file was stored")
	}
}
