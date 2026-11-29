package storage

import (
	"context"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/store"
)

// Object is an object as the index holds it.
type Object = store.StorageObject

// Index holds every object's version and body key. Its writes check the
// caller's precondition in the statement that writes, so the object store
// only ever holds immutable bodies and needs no conditional writes.
type Index interface {
	Get(ctx context.Context, workspaceID, instanceID, path string) (Object, bool, error)
	List(ctx context.Context, workspaceID, instanceID, prefix string) ([]Object, error)
	// Create reports false when the path already holds an object.
	Create(ctx context.Context, workspaceID string, o Object) (bool, error)
	// Replace reports false when the object is absent or not at version, and
	// otherwise returns the body key it held.
	Replace(ctx context.Context, workspaceID string, o Object, version string) (string, bool, error)
	// Delete reports false when the object is absent or not at version, and
	// otherwise returns the body key it held.
	Delete(ctx context.Context, workspaceID, instanceID, path, version string) (string, bool, error)
}

// NewIndex is the index in mcp_storage_objects, each call in the instance's workspace.
func NewIndex(database db.Database) Index { return dbIndex{db: database} }

type dbIndex struct{ db db.Database }

func (x dbIndex) Get(ctx context.Context, workspaceID, instanceID, path string) (Object, bool, error) {
	ws, err := scope.NewWorkspace(workspaceID, "")
	if err != nil {
		return Object{}, false, err
	}
	s, release, err := x.db.Read(ctx, ws)
	if err != nil {
		return Object{}, false, err
	}
	defer release()
	return store.StorageObjects{}.Get(ctx, s, instanceID, path)
}

func (x dbIndex) List(ctx context.Context, workspaceID, instanceID, prefix string) ([]Object, error) {
	ws, err := scope.NewWorkspace(workspaceID, "")
	if err != nil {
		return nil, err
	}
	s, release, err := x.db.Read(ctx, ws)
	if err != nil {
		return nil, err
	}
	defer release()
	return store.StorageObjects{}.List(ctx, s, instanceID, prefix)
}

func (x dbIndex) Create(ctx context.Context, workspaceID string, o Object) (created bool, err error) {
	err = x.write(ctx, workspaceID, func(ctx context.Context, s db.Session) error {
		created, err = store.StorageObjects{}.Create(ctx, s, o)
		return err
	})
	return created, err
}

func (x dbIndex) Replace(ctx context.Context, workspaceID string, o Object, version string) (previous string, replaced bool, err error) {
	err = x.write(ctx, workspaceID, func(ctx context.Context, s db.Session) error {
		previous, replaced, err = store.StorageObjects{}.Replace(ctx, s, o, version)
		return err
	})
	return previous, replaced, err
}

func (x dbIndex) Delete(ctx context.Context, workspaceID, instanceID, path, version string) (bodyKey string, deleted bool, err error) {
	err = x.write(ctx, workspaceID, func(ctx context.Context, s db.Session) error {
		bodyKey, deleted, err = store.StorageObjects{}.Delete(ctx, s, instanceID, path, version)
		return err
	})
	return bodyKey, deleted, err
}

func (x dbIndex) write(ctx context.Context, workspaceID string, fn func(ctx context.Context, s db.Session) error) error {
	ws, err := scope.NewWorkspace(workspaceID, "")
	if err != nil {
		return err
	}
	return x.db.Write(ctx, ws, fn)
}
