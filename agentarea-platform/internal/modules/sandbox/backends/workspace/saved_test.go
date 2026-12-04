package workspace

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/domain"
)

func TestASavedSandboxFileIsATaskFileWithItsDigest(t *testing.T) {
	repository, storage := inputsFixture(t)
	ctx := context.Background()
	storage.taskFile("report.md", "v1")
	storage.put(domain.TaskFilesPrefix("ws-1", "task-1")+"legacy.md", []byte("old"), "", nil)

	if got, err := repository.SavedDigest(ctx, "ws-1", "task-1", "report.md"); err != nil || got != digestOf("v1") {
		t.Fatalf("saved digest = %q %v", got, err)
	}
	if got, err := repository.SavedDigest(ctx, "ws-1", "task-1", "legacy.md"); err != nil || got != "" {
		t.Fatalf("a file stored without a sha256 = %q %v, want it to differ from anything", got, err)
	}
	if got, err := repository.SavedDigest(ctx, "ws-1", "task-1", "missing.md"); err != nil || got != "" {
		t.Fatalf("a missing file = %q %v", got, err)
	}
	if err := repository.SaveFile(ctx, "ws-1", "task-1", "report.md", bytes.NewReader([]byte("v2")), 2, digestOf("v2")); err != nil {
		t.Fatal(err)
	}
	object := storage.objects[domain.TaskFilesPrefix("ws-1", "task-1")+"report.md"]
	if string(object.body) != "v2" || object.metadata["sha256"] != digestOf("v2") {
		t.Fatalf("saved object = %q %v", object.body, object.metadata)
	}
	sizes, err := repository.SavedSizes(ctx, "ws-1", "task-1")
	if err != nil || len(sizes) != 2 || sizes["report.md"] != 2 {
		t.Fatalf("sizes = %v %v", sizes, err)
	}
	if err := repository.MarkSaved(ctx, "ws-1", "task-1", time.Unix(1700000000, 0).UTC()); err != nil {
		t.Fatal(err)
	}
	if _, ok := storage.objects[domain.TaskSavedMarkerKey("ws-1", "task-1")]; !ok {
		t.Fatal("no marker says the task's files were saved")
	}
	if err := repository.SaveFile(ctx, "ws-1", "task-1", "../escape", bytes.NewReader(nil), 0, digestOf("")); err == nil {
		t.Fatal("a path outside the task was saved")
	}
}
