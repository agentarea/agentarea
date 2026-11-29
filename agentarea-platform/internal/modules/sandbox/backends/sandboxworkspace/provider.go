// Package sandboxworkspace owns the durable-to-live workspace boundary for
// agent sandboxes. Sandbox runtimes provide compute; a Provider decides what
// task workspace exists and which immutable inputs must be materialized into it.
package sandboxworkspace

import (
	"context"
	"errors"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/workspace"
)

var ErrLifecycleUnsupported = errors.New("workspace lifecycle operation is unsupported")

// Mount is a provider-neutral description of a task workspace. Root is the
// path visible inside the sandbox; RevisionSHA256 names its inputs.
type Mount struct {
	WorkspaceID    string
	TaskID         string
	Root           string
	RevisionSHA256 string
	inputs         workspace.Inputs
}

// Plan is the downloads that bring a sandbox to a mount's inputs. Done is
// called once they landed. URLs are short-lived and never persisted.
type Plan struct {
	Downloads []workspace.Download
	done      func(context.Context) error
}

// Done records that the sandbox now holds the mount's inputs.
func (p *Plan) Done(ctx context.Context) error {
	if p.done == nil {
		return nil
	}
	return p.done(ctx)
}

// NewPlan is a plan whose Done runs done; for providers outside this package.
func NewPlan(downloads []workspace.Download, done func(context.Context) error) *Plan {
	return &Plan{Downloads: downloads, done: done}
}

// Ensurer is the minimum workspace data-plane capability required by the
// on-demand runtime path. Lifecycle capabilities stay separate so providers do
// not have to implement operations the control plane never calls.
type Ensurer interface {
	Ensure(context.Context, string, string) (*Mount, error)
	// Plan is what a sandbox hydrated at fromRevision ("" for a new one)
	// lacks of the mount's inputs.
	Plan(ctx context.Context, mount *Mount, fromRevision string) (*Plan, error)
}

type Archiver interface {
	Archive(context.Context, string, string) error
}

type Restorer interface {
	Restore(context.Context, string, string) error
}

type Deleter interface {
	Delete(context.Context, string, string) error
}

// Provider is retained as the composed full lifecycle contract for providers
// that support every operation. Runtime hydration intentionally depends only
// on Ensurer.
type Provider interface {
	Ensurer
	Archiver
	Restorer
	Deleter
}
