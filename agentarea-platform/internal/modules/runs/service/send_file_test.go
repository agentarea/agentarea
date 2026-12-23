package service

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	sandboxapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
)

type openTaskFiles struct{ sandboxapi.TaskFiles }

func (openTaskFiles) OpenFile(_ context.Context, ws, task, p string) (sandboxapi.FileStream, error) {
	if p != "outputs/v.mp4" {
		return sandboxapi.FileStream{}, sandboxapi.ErrFileNotFound
	}
	return sandboxapi.FileStream{Body: io.NopCloser(strings.NewReader(ws + "/" + task)), Size: -1}, nil
}

func TestACallSendsOnlyAFileOfItsTask(t *testing.T) {
	open := (&Service{d: Deps{TaskFiles: openTaskFiles{}}}).openTaskFile("w", "t")
	for _, p := range []string{"outputs/v.mp4", "/workspace/outputs/v.mp4"} {
		f, err := open(context.Background(), p)
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		if b, _ := io.ReadAll(f.Body); string(b) != "w/t" {
			t.Fatalf("%s: read %q", p, b)
		}
	}
	for p, want := range map[string]string{
		"outputs/none": "File outputs/none does not exist",
		"../t2/x":      "path escapes workspace sandbox: '../t2/x'",
		"/etc/passwd":  "path escapes workspace sandbox: '/etc/passwd'",
	} {
		if _, err := open(context.Background(), p); err == nil || err.Error() != want {
			t.Errorf("%s: %v, want %q", p, err, want)
		}
	}
}

type sendingCaller struct{ sent string }

func (c *sendingCaller) Call(ctx context.Context, inv ToolInvocation) (ToolOutput, error) {
	f, err := inv.OpenFile(ctx, "outputs/v.mp4")
	if err != nil {
		return ToolOutput{}, err
	}
	b, err := io.ReadAll(f.Body)
	c.sent = string(b)
	return ToolOutput{Success: inv.Retried}, err
}

func TestASubtasksCallSendsAFileOfTheTaskItWorksOn(t *testing.T) {
	c := &sendingCaller{}
	s := &Service{d: Deps{TaskFiles: openTaskFiles{}, Tools: map[string]ToolCaller{"openapi": c}}}
	p := testPrincipal()
	out, err := s.dispatch(context.Background(), p, ToolCall{TaskID: "child", Attempt: 2, RunMetadata: map[string]any{WorkspaceTaskKey: "parent"},
		Binding: api.ToolBinding{Source: "openapi"}}, nil)
	if err != nil || c.sent != p.WorkspaceID+"/parent" || !out.Success {
		t.Fatalf("sent %q, retried %v, %v", c.sent, out.Success, err)
	}
}
