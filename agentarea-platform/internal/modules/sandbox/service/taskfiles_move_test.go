package service

import (
	"context"
	"encoding/json"
	"testing"
)

func TestMoveManifestsToFilesGivesOldTasksTheirFiles(t *testing.T) {
	f, tw := timewebLike(t)
	ctx := context.Background()
	prefix := "workspaces/" + wsID + "/tasks/" + taskID
	put := func(key string, v any) {
		body, _ := json.Marshal(v)
		f.object(t, key, string(body))
	}
	f.object(t, prefix+"/objects/"+sha("%PDF"), "%PDF")
	f.object(t, prefix+"/objects/"+sha("# skill"), "# skill")
	manifest := prefix + "/manifests/2-" + sha("m") + ".json"
	put(manifest, map[string]any{"schema_version": 1, "entries": []map[string]any{
		{"relative_path": "inputs/attachments/estimate.pdf", "object_uri": "s3://artifacts/" + prefix + "/objects/" + sha("%PDF"), "sha256": sha("%PDF"), "size": 4, "content_type": "application/pdf"},
		{"relative_path": "inputs/skills/estimate-1a2b3c4d/SKILL.md", "object_uri": "s3://artifacts/" + prefix + "/objects/" + sha("# skill"), "sha256": sha("# skill"), "size": 7},
		{"relative_path": "gone.txt", "deleted": true},
	}})
	put(prefix+"/current.json", map[string]any{"schema_version": 1, "workspace_id": wsID, "task_id": taskID, "generation": 2, "manifest_uri": "s3://artifacts/" + manifest})

	dry, err := MoveManifestsToFiles(ctx, f.store, true)
	if err != nil || dry.Copied != 1 {
		t.Fatalf("dry run = %+v %v", dry, err)
	}
	if ok, _ := tw.Exists(ctx, wsID, taskID, "inputs/attachments/estimate.pdf"); ok {
		t.Fatal("a dry run copied")
	}
	report, err := MoveManifestsToFiles(ctx, f.store, false)
	if err != nil || report.Tasks != 1 || report.Copied != 1 || report.SkillFiles != 1 || len(report.Failed) != 0 {
		t.Fatalf("report = %+v %v", report, err)
	}
	if data, _, err := tw.Get(ctx, wsID, taskID, "inputs/attachments/estimate.pdf"); err != nil || string(data) != "%PDF" {
		t.Fatalf("moved file = %q %v", data, err)
	}
	again, err := MoveManifestsToFiles(ctx, f.store, false)
	if err != nil || again.Copied != 0 || again.Present != 1 {
		t.Fatalf("second run = %+v %v", again, err)
	}
}
