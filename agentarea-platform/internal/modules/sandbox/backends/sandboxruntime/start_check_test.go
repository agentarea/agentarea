package sandboxruntime

import (
	"context"
	"errors"
	"testing"
	"time"
)

var errNoFunds = errors.New("nothing left to pay for a sandbox")

func TestARefusedStartCreatesNoSandboxAndLeavesARunningOneAlone(t *testing.T) {
	manager, provider := newTestManager(t)
	refuse := true
	asked := 0
	manager.SetStartCheck(func(_ context.Context, workspaceID, taskID string) error {
		if asked++; workspaceID != "workspace-1" || taskID != "task-1" {
			t.Fatalf("asked about %s/%s", workspaceID, taskID)
		}
		if refuse {
			return errNoFunds
		}
		return nil
	})
	ctx := context.Background()
	if _, err := manager.ensure(ctx, "workspace-1", "task-1"); !errors.Is(err, errNoFunds) || provider.creates != 0 {
		t.Fatalf("error %v, created %d", err, provider.creates)
	}
	refuse = false
	if _, err := manager.ensure(ctx, "workspace-1", "task-1"); err != nil {
		t.Fatal(err)
	}
	refuse, asked = true, 0
	if _, err := manager.ensure(ctx, "workspace-1", "task-1"); err != nil || asked != 0 {
		t.Fatalf("a running sandbox was asked about %d times: %v", asked, err)
	}
}

func TestARefusedStartKeepsAPausedSandboxPausedForWorkAndReadableForFiles(t *testing.T) {
	manager, provider := pausingSandbox(t, &memTaskFiles{files: map[string]string{}})
	ctx := context.Background()
	if _, err := manager.ReapExpired(ctx, time.Now().Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	manager.SetStartCheck(func(context.Context, string, string) error { return errNoFunds })
	if _, err := manager.ExecuteSandbox(ctx, limitedRequest); !errors.Is(err, errNoFunds) {
		t.Fatalf("a command resumed the sandbox: %v", err)
	}
	if _, resumes, _, _ := provider.counts(); resumes != 0 {
		t.Fatalf("resumed %d times", resumes)
	}
	if _, err := manager.SandboxFileList(ctx, "workspace-1", "task-1", ""); err != nil {
		t.Fatalf("the files of a paused sandbox: %v", err)
	}
}
