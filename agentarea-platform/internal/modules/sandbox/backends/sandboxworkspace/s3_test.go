package sandboxworkspace

import (
	"context"
	"slices"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/workspace"
)

// fakeInputs is a task whose inputs are attachment.md and whose released sandbox saved report.md.
type fakeInputs struct {
	savedCalls int
	remembered []string
}

func (f *fakeInputs) CurrentInputs(_ context.Context, ws, task string) (workspace.Inputs, error) {
	return workspace.Inputs{WorkspaceID: ws, TaskID: task, Revision: "r2"}, nil
}

func (f *fakeInputs) Expand(context.Context, workspace.Inputs) ([]workspace.Input, error) {
	return []workspace.Input{{RelativePath: "inputs/attachment.md", Version: "v2"}}, nil
}

func (f *fakeInputs) InputsAt(context.Context, string, string, string) ([]workspace.Input, error) {
	return []workspace.Input{{RelativePath: "inputs/attachment.md", Version: "v1"}}, nil
}

func (f *fakeInputs) Saved(context.Context, string, string) ([]workspace.Input, error) {
	f.savedCalls++
	return []workspace.Input{{RelativePath: "report.md", Version: "s1"}}, nil
}

func (f *fakeInputs) Remember(_ context.Context, _ workspace.Inputs, inputs []workspace.Input) error {
	f.remembered = nil
	for _, in := range inputs {
		f.remembered = append(f.remembered, in.RelativePath)
	}
	return nil
}

func (f *fakeInputs) Sign(_ context.Context, inputs []workspace.Input) ([]workspace.Download, error) {
	out := make([]workspace.Download, 0, len(inputs))
	for _, in := range inputs {
		out = append(out, workspace.Download{RelativePath: in.RelativePath})
	}
	return out, nil
}

func planned(p *Plan) []string {
	var out []string
	for _, d := range p.Downloads {
		out = append(out, d.RelativePath)
	}
	return out
}

func TestANewSandboxIsGivenWhatItsTaskSavedAndALiveOneOnlyItsChangedInputs(t *testing.T) {
	repo := &fakeInputs{}
	provider, err := NewS3Provider(repo)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	mount, err := provider.Ensure(ctx, "ws-1", "task-1")
	if err != nil {
		t.Fatal(err)
	}

	fresh, err := provider.Plan(ctx, mount, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := planned(fresh); !slices.Equal(got, []string{"inputs/attachment.md", "report.md"}) {
		t.Fatalf("a new sandbox is given %v, want its inputs and what its task saved", got)
	}
	if err := fresh.Done(ctx); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(repo.remembered, []string{"inputs/attachment.md"}) {
		t.Fatalf("remembered %v: the view of a revision is its inputs alone", repo.remembered)
	}

	live, err := provider.Plan(ctx, mount, "r1")
	if err != nil {
		t.Fatal(err)
	}
	if got := planned(live); !slices.Equal(got, []string{"inputs/attachment.md"}) || repo.savedCalls != 1 {
		t.Fatalf("a live sandbox is given %v after %d saved listings, want only its changed input and no listing", got, repo.savedCalls)
	}
}
