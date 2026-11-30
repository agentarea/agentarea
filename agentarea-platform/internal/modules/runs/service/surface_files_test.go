package service

import (
	"reflect"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	sandboxapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
)

func TestASubtaskShowsWhatItDeliveredIntoItsParentsFiles(t *testing.T) {
	published := []sandboxapi.TaskArtifact{
		{ID: "art_1", Path: "outputs/video.mp4"}, {ID: "art_2", Path: "report.md"}, {ID: "art_3", Path: "outputs/cut.mp4"},
	}
	own := Task{Metadata: wirejson.Object{}}
	if files, paths := artifactsOf(own, "parent"); files != "parent" || !reflect.DeepEqual(delivered(published, paths), published) {
		t.Fatalf("own task: %s %v", files, delivered(published, paths))
	}
	child := Task{
		Metadata: wirejson.Object{{Key: WorkspaceTaskKey, Value: "parent"}},
		Result: wirejson.Object{
			{Key: "response", Value: "here is outputs/video.mp4"},
			{Key: "artifacts", Value: []any{"outputs/video.mp4", "outputs/cut.mp4"}},
		},
	}
	files, paths := artifactsOf(child, "child")
	if want := []sandboxapi.TaskArtifact{published[0], published[2]}; files != "parent" || !reflect.DeepEqual(delivered(published, paths), want) {
		t.Fatalf("subtask: %s %v", files, delivered(published, paths))
	}
	running := Task{Metadata: child.Metadata}
	if files, paths := artifactsOf(running, "child"); files != "parent" || len(delivered(published, paths)) != 0 {
		t.Fatalf("subtask before it delivers: %s %v", files, delivered(published, paths))
	}
}
