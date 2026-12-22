package runtime

import (
	"context"
	"errors"
	"fmt"
	"path"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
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
	files, err := r.d.State.Load(ctx, inst.WorkspaceID, inst.ConnectionID)
	if err != nil {
		return nil, nil, fmt.Errorf("read the files kept for MCP instance %s: %w", inst.ID, err)
	}
	return files, b, nil
}

// saveState keeps a workload's files before b removes it. Only the run that
// last started with the kept files gives them back: a container that never
// started, was replaced elsewhere, or is older than a push has nothing to
// keep. A failure keeps the workload: removing it would lose them.
func (r *Runtime) saveState(ctx context.Context, b workload.Backend, workspaceID, instanceID string) error {
	sb, ok := b.(workload.Stateful)
	if r.d.State == nil || !ok {
		return nil
	}
	current, err := r.stateRevision(ctx, instanceID)
	if err != nil || current == "" {
		return err
	}
	// A task's copy starts with the connection's files and gives none back:
	// copies that ran at once would overwrite each other's.
	if copied, err := r.isCopy(ctx, instanceID); err != nil || copied {
		return err
	}
	st, err := b.Status(ctx, instanceID)
	if errors.Is(err, workload.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect MCP instance %s before saving its files: %w", instanceID, err)
	}
	dir := st.Labels[workload.StatePathLabel]
	if dir == "" || st.Labels[workload.StateRevisionLabel] != current {
		r.d.Log.InfoContext(ctx, "an MCP workload is not the run whose files are kept; they are not taken from it", "instance_id", instanceID)
		return nil
	}
	raw, err := sb.Save(ctx, instanceID)
	if errors.Is(err, workload.ErrNotFound) || err == nil && raw == nil {
		return nil
	}
	var files []byte
	if err == nil {
		// The machine's archive is not trusted to hold only what it should.
		files, err = workload.NormalizeState(raw, path.Base(dir))
	}
	if refused := (*workload.StateError)(nil); errors.As(err, &refused) {
		// Files that can never be kept must not hold the workload for good.
		r.d.Log.ErrorContext(ctx, "an MCP server's files cannot be kept; those of its previous run stay", "instance_id", instanceID, "error", err)
		return nil
	}
	if err != nil {
		return fmt.Errorf("save the files of MCP instance %s: %w", instanceID, err)
	}
	if err := r.d.State.Save(ctx, workspaceID, instanceID, files); err != nil {
		return fmt.Errorf("keep the files of MCP instance %s: %w", instanceID, err)
	}
	return nil
}

func (r *Runtime) stateRevision(ctx context.Context, instanceID string) (string, error) {
	id, err := parseID(instanceID)
	if err != nil {
		return "", err
	}
	var rev string
	err = r.readQ(ctx, func(s *store.Queries) error {
		rev, err = s.StateRevision(ctx, id)
		if store.IsNoRows(err) {
			return nil
		}
		return err
	})
	if err != nil {
		return "", fmt.Errorf("read which run of MCP instance %s keeps its files: %w", instanceID, err)
	}
	return rev, nil
}

// setStateRevision makes revision the run whose files are kept; uuid.Nil: none.
func (r *Runtime) setStateRevision(ctx context.Context, instanceID string, revision uuid.UUID) error {
	id, err := parseID(instanceID)
	if err != nil {
		return err
	}
	if err := r.d.DB.Global().Write(ctx, func(ctx context.Context, q db.Querier) error {
		return store.New(q).SetStateRevision(ctx, store.SetStateRevisionParams{InstanceID: id,
			Revision: uuid.NullUUID{UUID: revision, Valid: revision != uuid.Nil}})
	}); err != nil {
		return fmt.Errorf("record which run of MCP instance %s keeps its files: %w", instanceID, err)
	}
	return nil
}

// staleState is whether a workload that exists is not the run its files are
// kept from, though its spec keeps some: it is replaced, not used.
func (r *Runtime) staleState(ctx context.Context, inst *instance, st workload.Status) (bool, error) {
	if r.d.State == nil {
		return false, nil
	}
	dir, err := statePath(inst.Spec)
	if err != nil || dir == "" {
		return false, err
	}
	current, err := r.stateRevision(ctx, inst.ID)
	return err == nil && (current == "" || st.Labels[workload.StateRevisionLabel] != current), err
}

// PullState returns the files kept for an instance, nil when there are none:
// those of its last finished run, not of one still going.
func (r *Runtime) PullState(ctx context.Context, instanceID string) ([]byte, error) {
	inst, err := r.keeper(ctx, instanceID)
	if err != nil {
		return nil, err
	}
	return r.d.State.Load(ctx, inst.WorkspaceID, inst.ConnectionID)
}

// PushState replaces the files kept for an instance. A workload that runs is
// no longer the one they are taken from, so it is stopped or, when that
// fails, replaced on the next call. Tasks' copies started with the old files,
// so they stop too. One serving a call is a conflict, and nothing changed.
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
	if _, err := r.keeper(ctx, instanceID); err != nil {
		return err
	}
	if err := r.retireCopies(ctx, instanceID, ReasonFilesReplaced); err != nil {
		return pushRefusal(err)
	}
	err = r.withInstanceLock(ctx, instanceID, func(ctx context.Context) error {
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
			return gateway.ErrInstanceBusy
		}
		if err := r.d.State.Save(ctx, inst.WorkspaceID, inst.ConnectionID, files); err != nil {
			return err
		}
		if err := r.setStateRevision(ctx, inst.ID, uuid.Nil); err != nil {
			return err
		}
		if err := r.forgetCopyRevisions(ctx, id); err != nil {
			return err
		}
		if !live(inst.State) {
			return nil
		}
		err = r.resolveForRemoval(ctx, inst)
		if err == nil {
			err = r.retireNow(ctx, id, inst, ReasonFilesReplaced)
		}
		if err != nil {
			r.d.Log.WarnContext(ctx, "an MCP workload whose files were replaced did not stop; the next call replaces it", "instance_id", inst.ID, "error", err)
		}
		return nil
	})
	if err != nil {
		return pushRefusal(err)
	}
	// The files are replaced. A copy that started in between may have the old
	// ones: one that does not stop now is replaced on its next call.
	if err := r.retireCopies(ctx, instanceID, ReasonFilesReplaced); err != nil {
		r.d.Log.WarnContext(ctx, "a task's copy whose files were replaced did not stop; the next call replaces it", "instance_id", instanceID, "error", err)
	}
	return nil
}

// KeepTaskState makes what a task's running copy holds the files every later
// start of the connection's server begins with. The copy and those of other
// tasks run on; the connection's own server is replaced on its next call.
func (r *Runtime) KeepTaskState(ctx context.Context, connectionID, taskID string) error {
	inst, err := r.keeper(ctx, connectionID)
	if err != nil {
		return err
	}
	if !perTask(inst.Spec) {
		return &domain.Invalid{Msg: "this MCP server runs no copy for each task; its files are kept when it stops"}
	}
	conn, err := parseID(connectionID)
	if err != nil {
		return err
	}
	id := copyID(conn, taskID).String()
	taken, err := r.loadContainer(ctx, id)
	if errors.Is(err, gateway.ErrInstanceNotFound) || err == nil && taken.State != "ready" {
		return &retirementError{conflict: true, err: errors.New("the task's MCP server is not running")}
	}
	if err != nil {
		return err
	}
	if err := r.resolveForRemoval(ctx, taken); err != nil {
		return err
	}
	if taken.unreachable {
		return &retirementError{conflict: true, err: errors.New("the machine the task's MCP server runs on is not connected")}
	}
	b, ok := r.backendOf(taken).(workload.Stateful)
	if !ok {
		return ErrNoState
	}
	// A push in between makes the copy outdated: its files, perhaps a login
	// just revoked, must not come back over the pushed ones.
	revision, err := r.stateRevision(ctx, id)
	if err != nil {
		return err
	}
	files, err := r.peekState(ctx, b, id, revision)
	if err != nil {
		return err
	}
	return pushRefusal(r.withInstanceLock(ctx, connectionID, func(ctx context.Context) error {
		inst, err := r.keeper(ctx, connectionID)
		if err != nil {
			return err
		}
		if now, err := r.stateRevision(ctx, id); err != nil {
			return err
		} else if now != revision {
			return errOutdatedCopy
		}
		// The connection's own server is replaced on its next call, which would
		// cut off one it serves now.
		var active bool
		if err := r.readQ(ctx, func(s *store.Queries) error {
			active, err = s.LiveLeaseExists(ctx, conn)
			return err
		}); err != nil {
			return err
		}
		if active {
			return gateway.ErrInstanceBusy
		}
		if err := r.d.State.Save(ctx, inst.WorkspaceID, inst.ConnectionID, files); err != nil {
			return fmt.Errorf("keep the files of a task's MCP server %s: %w", id, err)
		}
		return r.setStateRevision(ctx, inst.ID, uuid.Nil)
	}))
}

var errOutdatedCopy = &retirementError{conflict: true, err: errors.New("the connection's files were replaced after the task's MCP server started")}

func (r *Runtime) peekState(ctx context.Context, b workload.Stateful, instanceID, revision string) ([]byte, error) {
	dir, started := "", ""
	raw, err := b.Peek(ctx, instanceID)
	if err == nil && raw != nil {
		var st workload.Status
		if st, err = b.(workload.Backend).Status(ctx, instanceID); err == nil {
			dir, started = st.Labels[workload.StatePathLabel], st.Labels[workload.StateRevisionLabel]
		}
	}
	switch refused := (*workload.StateError)(nil); {
	case errors.Is(err, workload.ErrStateUnsupported):
		return nil, &domain.Invalid{Msg: "this machine's agent cannot read a running server's files; update it"}
	case errors.As(err, &refused):
		return nil, &domain.Invalid{Msg: refused.Error()}
	case err != nil:
		return nil, fmt.Errorf("read the files of MCP instance %s: %w", instanceID, err)
	case dir == "":
		return nil, ErrNoState
	case revision == "" || started != revision:
		return nil, errOutdatedCopy
	}
	files, err := workload.NormalizeState(raw, path.Base(dir))
	if refused := (*workload.StateError)(nil); errors.As(err, &refused) {
		return nil, &domain.Invalid{Msg: refused.Error()}
	}
	return files, err
}

// forgetCopyRevisions makes every copy of a connection stale (staleState).
func (r *Runtime) forgetCopyRevisions(ctx context.Context, connectionID uuid.UUID) error {
	if err := r.d.DB.Global().Write(ctx, func(ctx context.Context, q db.Querier) error {
		return store.New(q).ForgetCopyRevisions(ctx, uuid.NullUUID{UUID: connectionID, Valid: true})
	}); err != nil {
		return fmt.Errorf("mark the task copies of MCP instance %s outdated: %w", connectionID, err)
	}
	return nil
}

func pushRefusal(err error) error {
	if errors.Is(err, gateway.ErrInstanceBusy) || errors.Is(err, gateway.ErrStartInProgress) {
		return &retirementError{conflict: true, err: err}
	}
	return err
}

// DropState deletes the files kept for a deleted instance, under its lock: a
// push that waited for it finds the instance gone.
func (r *Runtime) DropState(ctx context.Context, workspaceID, instanceID string) error {
	if r.d.State == nil {
		return nil
	}
	return r.withInstanceLock(ctx, instanceID, func(ctx context.Context) error {
		return r.d.State.Delete(ctx, workspaceID, instanceID)
	})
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
