package sandboxworkspace

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/workspace"
)

type inputsRepository interface {
	CurrentInputs(context.Context, string, string) (workspace.Inputs, error)
	Expand(context.Context, workspace.Inputs) ([]workspace.Input, error)
	InputsAt(context.Context, string, string, string) ([]workspace.Input, error)
	Remember(context.Context, workspace.Inputs, []workspace.Input) error
	Saved(context.Context, string, string) ([]workspace.Input, error)
	Sign(context.Context, []workspace.Input) ([]workspace.Download, error)
}

// S3Provider reads a task's inputs from the task files in object storage.
// The live directory is owned by the selected sandbox runtime; the plan it
// returns is materialized by the Go runtime wrapper.
type S3Provider struct {
	repository inputsRepository
}

func NewS3Provider(repository inputsRepository) (*S3Provider, error) {
	if repository == nil {
		return nil, fmt.Errorf("workspace inputs repository is required")
	}
	return &S3Provider{repository: repository}, nil
}

func (p *S3Provider) Ensure(ctx context.Context, workspaceID, taskID string) (*Mount, error) {
	inputs, err := p.repository.CurrentInputs(ctx, workspaceID, taskID)
	if err != nil {
		return nil, err
	}
	return &Mount{WorkspaceID: workspaceID, TaskID: taskID, Root: "/workspace", RevisionSHA256: inputs.Revision, inputs: inputs}, nil
}

// Plan is what a sandbox at fromRevision lacks of the mount's inputs: all of
// them for a new sandbox, or one whose recorded inputs are gone.
func (p *S3Provider) Plan(ctx context.Context, mount *Mount, fromRevision string) (*Plan, error) {
	current, err := p.repository.Expand(ctx, mount.inputs)
	if err != nil {
		return nil, err
	}
	todo := current
	if fromRevision == "" {
		// A new sandbox is also given what a released one saved; a live one has it already.
		saved, err := p.repository.Saved(ctx, mount.WorkspaceID, mount.TaskID)
		if err != nil {
			return nil, err
		}
		todo = append(slices.Clone(current), saved...)
	} else {
		previous, err := p.repository.InputsAt(ctx, mount.WorkspaceID, mount.TaskID, fromRevision)
		switch {
		case err == nil:
			todo = workspace.Changed(previous, current)
		case !errors.Is(err, workspace.ErrWorkspaceNotFound):
			return nil, err
		}
	}
	downloads, err := p.repository.Sign(ctx, todo)
	if err != nil {
		return nil, err
	}
	return &Plan{Downloads: downloads, done: func(ctx context.Context) error {
		return p.repository.Remember(ctx, mount.inputs, current)
	}}, nil
}

// Inputs are retention-managed task files; a live volume is never archived.
func (*S3Provider) Archive(context.Context, string, string) error {
	return fmt.Errorf("%w: the S3 provider cannot snapshot a live runtime volume", ErrLifecycleUnsupported)
}

func (*S3Provider) Restore(context.Context, string, string) error {
	return fmt.Errorf("%w: no full workspace archive exists", ErrLifecycleUnsupported)
}

func (*S3Provider) Delete(context.Context, string, string) error {
	return fmt.Errorf("%w: durable task inputs are retention-managed", ErrLifecycleUnsupported)
}
