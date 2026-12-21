package runtime

import (
	"context"
	"errors"
	"fmt"
	"path"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/gateway"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/store"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/workload"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/service"
)

// StateStore keeps, per instance, the files its server has between runs.
type StateStore interface {
	// Load returns nil when nothing is kept yet.
	Load(ctx context.Context, workspaceID, instanceID string) ([]byte, error)
	Save(ctx context.Context, workspaceID, instanceID string, state []byte) error
	Delete(ctx context.Context, workspaceID, instanceID string) error
}

// ErrNoState is a connection whose server keeps no files.
var ErrNoState error = &domain.Invalid{Msg: "this MCP server keeps no files: its spec declares no state path, or this deployment keeps none"}

var _ service.RuntimeFiles = (*Runtime)(nil)

// statePath reads json_spec.state: only {"path": "/dir"} is one.
func statePath(js map[string]any) (string, error) {
	raw, ok := js["state"]
	if !ok || raw == nil {
		return "", nil
	}
	v, _ := raw.(map[string]any)
	p, isPath := v["path"].(string)
	if len(v) != 1 || !isPath {
		return "", &SpecRefusedError{Reason: `json_spec.state must be {"path": "/directory"}`}
	}
	if err := workload.ValidateStatePath(p); err != nil {
		return "", err
	}
	return p, nil
}

// loadState reads the files a workload starts with and the backend that takes
// them; a nil backend for a server that keeps none.
func (r *Runtime) loadState(ctx context.Context, inst *instance, spec workload.Spec) ([]byte, workload.Stateful, error) {
	if spec.StatePath == "" {
		return nil, nil, nil
	}
	b, ok := r.backendOf(inst).(workload.Stateful)
	if !ok {
		return nil, nil, &SpecRefusedError{Reason: "this MCP server keeps files between runs, which only a machine of the workspace can do; choose one for it"}
	}
	files, err := r.d.State.Load(ctx, inst.WorkspaceID, inst.ID)
	if err != nil {
		return nil, nil, fmt.Errorf("read the files kept for MCP instance %s: %w", inst.ID, err)
	}
	return files, b, nil
}

// saveState keeps a workload's files before it is removed. A failure keeps
// the workload: removing it would lose them.
func (r *Runtime) saveState(ctx context.Context, inst *instance) error {
	if r.d.State == nil {
		return nil
	}
	dir, err := statePath(inst.Spec)
	if err != nil || dir == "" {
		// A spec that no longer reads never started this workload with files.
		return nil //nolint:nilerr // see above
	}
	b, ok := r.backendOf(inst).(workload.Stateful)
	if !ok {
		return nil
	}
	raw, err := b.Save(ctx, inst.ID)
	// A workload started before its spec kept files, or by an agent that keeps
	// none, never had any.
	if errors.Is(err, workload.ErrNotFound) || errors.Is(err, workload.ErrStateUnsupported) || err == nil && raw == nil {
		return nil
	}
	var files []byte
	if err == nil {
		// The machine's archive is not trusted to hold only what it should.
		files, err = workload.NormalizeState(raw, path.Base(dir))
	}
	if refused := (*workload.StateError)(nil); errors.As(err, &refused) {
		// Files that can never be kept must not hold the workload for good.
		r.d.Log.ErrorContext(ctx, "an MCP server's files cannot be kept; those of its previous run stay", "instance_id", inst.ID, "error", err)
		return nil
	}
	if err != nil {
		return fmt.Errorf("save the files of MCP instance %s: %w", inst.ID, err)
	}
	if err := r.d.State.Save(ctx, inst.WorkspaceID, inst.ID, files); err != nil {
		return fmt.Errorf("keep the files of MCP instance %s: %w", inst.ID, err)
	}
	return nil
}

// PullState returns the files kept for an instance, nil when there are none:
// those of its last finished run, not of one still going.
func (r *Runtime) PullState(ctx context.Context, instanceID string) ([]byte, error) {
	inst, err := r.keeper(ctx, instanceID)
	if err != nil {
		return nil, err
	}
	return r.d.State.Load(ctx, inst.WorkspaceID, inst.ID)
}

// PushState replaces the files kept for an instance. Its workload is stopped
// first, or its own files would replace these when it stops; one serving a
// call is gateway.ErrInstanceBusy.
func (r *Runtime) PushState(ctx context.Context, instanceID string, archive []byte) error {
	files, err := workload.NormalizeState(archive, "")
	if refused := (*workload.StateError)(nil); errors.As(err, &refused) {
		return &domain.Invalid{Msg: refused.Error()}
	}
	if err != nil {
		return err
	}
	id, err := parseID(instanceID)
	if err != nil {
		return err
	}
	return r.withInstanceLock(ctx, instanceID, func(ctx context.Context) error {
		inst, err := r.keeper(ctx, instanceID)
		if err != nil {
			return err
		}
		var active bool
		if err := r.readQ(ctx, func(s *store.Queries) error {
			active, err = s.LiveLeaseExists(ctx, id)
			return err
		}); err != nil {
			return err
		}
		if active {
			return &retirementError{conflict: true, err: gateway.ErrInstanceBusy}
		}
		if live(inst.State) {
			if err := r.resolveForRemoval(ctx, inst); err != nil {
				return err
			}
			if err := r.retireNow(ctx, id, inst, ReasonFilesReplaced); err != nil {
				return err
			}
		}
		return r.d.State.Save(ctx, inst.WorkspaceID, inst.ID, files)
	})
}

// DropState deletes the files kept for an instance about to be deleted,
// whatever its spec says now.
func (r *Runtime) DropState(ctx context.Context, workspaceID, instanceID string) error {
	if r.d.State == nil {
		return nil
	}
	return r.d.State.Delete(ctx, workspaceID, instanceID)
}

func (r *Runtime) keeper(ctx context.Context, instanceID string) (*instance, error) {
	inst, err := r.loadContainer(ctx, instanceID)
	if err != nil {
		return nil, err
	}
	dir, err := statePath(inst.Spec)
	if err != nil {
		return nil, err
	}
	if r.d.State == nil || dir == "" {
		return nil, ErrNoState
	}
	return inst, nil
}
