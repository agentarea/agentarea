package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
)

func TestArtifactURLSignsTheOneObjectAnArtifactIs(t *testing.T) {
	f := newFixture(t, Deps{})
	ctx := context.Background()
	tw := f.svc.TaskWorkspace()
	id, twice := "art_"+strings.Repeat("a", 32), "art_"+strings.Repeat("b", 32)
	key := "workspaces/" + wsID + "/tasks/" + taskID + "/artifacts/" + id + "/AgentArea.pptx"
	for k, body := range map[string]string{
		key: "deck",
		"workspaces/" + wsID + "/tasks/" + taskID + "/artifacts/" + twice + "/a.txt": "a",
		"workspaces/" + wsID + "/tasks/" + taskID + "/artifacts/" + twice + "/b.txt": "b",
	} {
		if err := f.store.Put(ctx, k, strings.NewReader(body), int64(len(body)), blobOpts("")); err != nil {
			t.Fatal(err)
		}
	}
	u, err := tw.ArtifactURL(ctx, wsID, taskID, id, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if u.URL != "https://s3.test/"+key || u.Path != "AgentArea.pptx" || u.Size != 4 {
		t.Fatalf("signed %+v", u)
	}
	for _, missing := range []string{"art_" + strings.Repeat("c", 32), twice, "art_x", "../" + id} {
		if _, err := tw.ArtifactURL(ctx, wsID, taskID, missing, time.Minute); !errors.Is(err, api.ErrFileNotFound) {
			t.Fatalf("%q: %v", missing, err)
		}
	}
	if _, err := tw.ArtifactURL(ctx, wsID, "../t", id, time.Minute); !errors.Is(err, api.ErrWorkspaceInvalid) {
		t.Fatalf("bad task: %v", err)
	}
}
