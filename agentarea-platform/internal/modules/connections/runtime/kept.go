package runtime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	ksecrets "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/secrets"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/store"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/workload"
)

const (
	// keptFor is how long files no server started with stay.
	keptFor = 30 * 24 * time.Hour
	// uploadTime bounds writing an object before its row is active.
	uploadTime = time.Hour
)

// kept is one set of files and who may start with them. No machine, or no
// code, is the first start's to decide.
type kept struct {
	machine uuid.NullUUID
	code    string
	files   []byte
}

// machineKey is the machine of a kept set; the nil id is the platform.
func machineKey(dataplaneID string) (uuid.UUID, error) {
	if dataplaneID == "" {
		return uuid.Nil, nil
	}
	id, err := uuid.Parse(dataplaneID)
	if err != nil {
		return uuid.Nil, fmt.Errorf("data plane id %q: %w", dataplaneID, err)
	}
	return id, nil
}

// codeOf names what runs with the kept files: the image's repository, the
// command, the directory and the environment. Whoever may edit a connection
// can change these, and must not get the logins with a program of their own.
// A new version of the same image is the same code, and so is another value
// of the same secret.
func (r *Runtime) codeOf(js map[string]any) (string, error) {
	var spec workload.Spec
	if err := r.applyTransport(&spec, js); err != nil {
		return "", err
	}
	dir, err := statePath(js)
	if err != nil {
		return "", err
	}
	env := map[string]any{}
	values, _ := js["environment"].(map[string]any)
	for name, v := range values {
		if _, isRef, _ := ksecrets.ParseReference(v); isRef {
			env[name] = nil
			continue
		}
		env[name] = fmt.Sprint(v)
	}
	for _, name := range stringList(js["env_vars"]) {
		env[name] = nil
	}
	raw, err := json.Marshal([]any{imageName(spec.Image), spec.Command, dir, env})
	if err != nil {
		return "", fmt.Errorf("name what an MCP server runs: %w", err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

// claimFiles returns the files a server starts with on a machine, nil for
// none, and keeps them for longer.
func (r *Runtime) claimFiles(ctx context.Context, inst *instance, code string) ([]byte, error) {
	conn, err := parseID(inst.ConnectionID)
	if err != nil {
		return nil, err
	}
	machine, err := machineKey(inst.DataplaneID)
	if err != nil {
		return nil, err
	}
	var id uuid.UUID
	err = r.readQ(ctx, func(s *store.Queries) error {
		id, err = s.ClaimKeptFiles(ctx, store.ClaimKeptFilesParams{ConnectionID: conn, DataplaneID: machine, Code: code, TtlSeconds: keptFor.Seconds()})
		return err
	})
	if store.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find the files kept for MCP instance %s: %w", inst.ID, err)
	}
	return r.d.State.Load(ctx, inst.WorkspaceID, id.String())
}

// keepFiles stores sets and makes them active at once. They replace every
// set of the connection, or with only their own origin that one.
func (r *Runtime) keepFiles(ctx context.Context, workspaceID, connectionID string, ownOrigin bool, sets ...kept) error {
	conn, err := parseID(connectionID)
	if err != nil {
		return err
	}
	ids := make([]uuid.UUID, len(sets))
	for i, set := range sets {
		ids[i] = uuid.New()
		// The row first: an object without one would never be deleted.
		if err := r.d.DB.Global().Write(ctx, func(ctx context.Context, q db.Querier) error {
			return store.New(q).ReserveKeptFiles(ctx, store.ReserveKeptFilesParams{ID: ids[i], ConnectionID: conn, WorkspaceID: workspaceID,
				DataplaneID: set.machine, Code: set.code, TtlSeconds: uploadTime.Seconds()})
		}); err != nil {
			return fmt.Errorf("record the files of MCP instance %s: %w", connectionID, err)
		}
		if err := r.d.State.Save(ctx, workspaceID, ids[i].String(), set.files); err != nil {
			return fmt.Errorf("keep the files of MCP instance %s: %w", connectionID, err)
		}
	}
	var dropped []uuid.UUID
	if err := r.d.DB.Global().Write(ctx, func(ctx context.Context, q db.Querier) error {
		dropped = nil
		s := store.New(q)
		if !ownOrigin {
			if dropped, err = s.DropKeptFiles(ctx, conn); err != nil {
				return err
			}
		}
		for i, set := range sets {
			if ownOrigin {
				old, err := s.DropKeptFilesOf(ctx, store.DropKeptFilesOfParams{ConnectionID: conn, DataplaneID: set.machine.UUID, Code: set.code})
				if err != nil {
					return err
				}
				dropped = append(dropped, old...)
			}
			n, err := s.ActivateKeptFiles(ctx, store.ActivateKeptFilesParams{ID: ids[i], TtlSeconds: keptFor.Seconds()})
			if err != nil {
				return err
			}
			if n != 1 {
				return errors.New("writing the files took too long")
			}
		}
		return nil
	}); err != nil {
		return fmt.Errorf("replace the files of MCP instance %s: %w", connectionID, err)
	}
	for _, id := range dropped {
		if err := r.eraseFiles(ctx, workspaceID, id); err != nil {
			r.d.Log.WarnContext(ctx, "replaced files of an MCP server were not deleted; the next sweep deletes them", "instance_id", connectionID, "error", err)
		}
	}
	return nil
}

// withAdded is the connection's sets with files added to each. A server that
// none of them is for gets the added files alone.
func (r *Runtime) withAdded(ctx context.Context, inst *instance, target kept) ([]kept, error) {
	conn, err := parseID(inst.ConnectionID)
	if err != nil {
		return nil, err
	}
	var rows []store.KeptFilesOfRow
	if err := r.readQ(ctx, func(s *store.Queries) error {
		rows, err = s.KeptFilesOf(ctx, conn)
		return err
	}); err != nil {
		return nil, fmt.Errorf("list the files of MCP instance %s: %w", inst.ID, err)
	}
	var sets []kept
	reached := false
	for _, row := range rows {
		old, err := r.d.State.Load(ctx, inst.WorkspaceID, row.ID.String())
		if err != nil {
			return nil, err
		}
		set := kept{machine: row.DataplaneID, code: row.Code, files: target.files}
		if old != nil {
			if set.files, err = workload.MergeState(old, target.files); err != nil {
				return nil, err
			}
		}
		sets = append(sets, set)
		reached = reached || (row.Code == "" || row.Code == target.code) &&
			(!row.DataplaneID.Valid || !target.machine.Valid || row.DataplaneID == target.machine)
	}
	if !reached {
		sets = append(sets, target)
	}
	return slices.Clip(sets), nil
}

// targetOf is whose files an upload is: of what the connection runs now,
// where it says it runs.
func (r *Runtime) targetOf(ctx context.Context, inst *instance, files []byte) (kept, error) {
	conn, err := parseID(inst.ConnectionID)
	if err != nil {
		return kept{}, err
	}
	code, err := r.codeOf(inst.Spec)
	if err != nil {
		return kept{}, err
	}
	var at store.PlacementRow
	if err := r.readQ(ctx, func(s *store.Queries) error {
		at, err = s.Placement(ctx, conn)
		return err
	}); err != nil {
		return kept{}, fmt.Errorf("read where MCP instance %s runs: %w", inst.ID, err)
	}
	out := kept{code: code, files: files}
	switch at.RunOn {
	case runOnMachine:
		out.machine = at.DataplaneID
	case runOnPlatform:
		out.machine = uuid.NullUUID{Valid: true}
	}
	return out, nil
}

func (r *Runtime) eraseFiles(ctx context.Context, workspaceID string, id uuid.UUID) error {
	if err := r.d.State.Delete(ctx, workspaceID, id.String()); err != nil {
		return err
	}
	return r.d.DB.Global().Write(ctx, func(ctx context.Context, q db.Querier) error { return store.New(q).DeleteKeptFiles(ctx, id) })
}

// EraseExpiredFiles deletes the files nobody started with for keptFor, the
// replaced ones, and those whose connection is gone.
func (r *Runtime) EraseExpiredFiles(ctx context.Context) error {
	if r.d.State == nil {
		return nil
	}
	var rows []store.ExpiredKeptFilesRow
	if err := r.readQ(ctx, func(s *store.Queries) error {
		var err error
		rows, err = s.ExpiredKeptFiles(ctx)
		return err
	}); err != nil {
		return fmt.Errorf("list expired MCP server files: %w", err)
	}
	var errs []error
	for _, row := range rows {
		if err := r.eraseFiles(ctx, row.WorkspaceID, row.ID); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
