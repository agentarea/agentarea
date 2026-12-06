package service

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/blob"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/domain"
)

func TestAGoneSandboxsFilesAreReadFromWhatItSaved(t *testing.T) {
	m := newFakeManager(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusGone) })
	f := newFixture(t, Deps{Manager: Manager{URL: m.srv.URL, FileSecret: fileKey}})
	tf, ctx := f.svc.TaskFiles(), context.Background()
	saved := []api.WorkspaceFile{
		{Path: "report.md", Data: []byte("# report")}, {Path: "outputs/x.csv", Data: []byte("a,b")},
		{Path: "outputs-old/y.csv", Data: []byte("c")}, {Path: "outputs.md", Data: []byte("d")},
	}
	if err := f.svc.Workspaces().PutFiles(ctx, wsID, taskID, saved, api.WriteOptions{}); err != nil {
		t.Fatal(err)
	}

	if _, err := tf.ListFiles(ctx, wsID, taskID, "", false); !errors.Is(err, api.ErrSandboxExpired) {
		t.Fatalf("a task whose sandbox was never saved = %v, want the sandbox expired: its stored files are not all it had", err)
	}
	if _, err := tf.ReadFile(ctx, wsID, taskID, "report.md", false); !errors.Is(err, api.ErrSandboxExpired) {
		t.Fatalf("a file of a task never saved = %v, want the sandbox expired", err)
	}

	marker := domain.TaskSavedMarkerKey(wsID, taskID)
	if err := f.store.Put(ctx, marker, bytes.NewReader([]byte(`{}`)), 2, blob.PutOptions{ContentType: "application/json"}); err != nil {
		t.Fatal(err)
	}
	paths, err := tf.ListFiles(ctx, wsID, taskID, "", false)
	if err != nil || strings.Join(paths, ",") != "outputs-old/y.csv,outputs.md,outputs/x.csv,report.md" {
		t.Fatalf("paths = %v %v", paths, err)
	}
	for _, prefix := range []string{"outputs", "outputs/"} {
		if paths, err = tf.ListFiles(ctx, wsID, taskID, prefix, false); err != nil || strings.Join(paths, ",") != "outputs/x.csv" {
			t.Fatalf("paths under %q = %v %v: a prefix is a directory, as the live sandbox takes it", prefix, paths, err)
		}
	}
	if paths, err = tf.ListFiles(ctx, wsID, taskID, "report.md", false); err != nil || strings.Join(paths, ",") != "report.md" {
		t.Fatalf("a file as the prefix = %v %v", paths, err)
	}
	d, err := tf.ReadFile(ctx, wsID, taskID, "report.md", false)
	if err != nil {
		t.Fatal(err)
	}
	if body := readDownload(t, d); body != "# report" || d.Header.Get("Content-Disposition") == "" || d.Header.Get("Content-Length") != "8" {
		t.Fatalf("body = %q, headers %v", body, d.Header)
	}
	_, err = tf.ReadFile(ctx, wsID, taskID, "missing.txt", false)
	wantTaskFileError(t, err, 404, "Sandbox file not found")
}
