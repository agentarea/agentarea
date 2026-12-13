package store

import (
	"context"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
)

// StorageObjects is the mcp_storage_objects repository: the objects MCP app
// storage holds, one row per instance and path. A write's precondition is
// checked by the statement that writes the row.
type StorageObjects struct{}

// StorageObject is one row; Version is the ETag the storage API hands out.
type StorageObject struct {
	InstanceID  string
	Path        string
	Version     string
	Size        int64
	SHA256      string
	ContentType string
	BodyKey     string
	UpdatedAt   time.Time
}

// StorageInstance is an MCP instance whose objects the storage import reads.
type StorageInstance struct {
	ID          string
	WorkspaceID string
}

const storageObjectColumns = `instance_id, path, version, size, sha256, content_type, body_key, updated_at`

type scanner interface{ Scan(dest ...any) error }

func scanStorageObject(row scanner) (StorageObject, error) {
	var o StorageObject
	err := row.Scan(&o.InstanceID, &o.Path, &o.Version, &o.Size, &o.SHA256, &o.ContentType, &o.BodyKey, &o.UpdatedAt)
	return o, err
}

// Get is the instance's object at path; false when there is none.
func (StorageObjects) Get(ctx context.Context, s db.Session, instanceID, path string) (StorageObject, bool, error) {
	o, err := scanStorageObject(s.Q().QueryRow(ctx, `SELECT `+storageObjectColumns+` FROM mcp_storage_objects
		WHERE workspace_id = $1 AND instance_id = $2 AND path = $3`, s.Workspace().ID(), instanceID, path))
	if IsNoRows(err) {
		return StorageObject{}, false, nil
	}
	return o, err == nil, err
}

// List is the instance's objects whose path starts with prefix, in byte order.
func (StorageObjects) List(ctx context.Context, s db.Session, instanceID, prefix string) ([]StorageObject, error) {
	rows, err := s.Q().Query(ctx, `SELECT `+storageObjectColumns+` FROM mcp_storage_objects
		WHERE workspace_id = $1 AND instance_id = $2 AND starts_with(path, $3) ORDER BY path`,
		s.Workspace().ID(), instanceID, prefix)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StorageObject{}
	for rows.Next() {
		o, err := scanStorageObject(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// Create inserts o; false when the path already holds an object.
func (StorageObjects) Create(ctx context.Context, s db.Session, o StorageObject) (bool, error) {
	tag, err := s.Q().Exec(ctx, `INSERT INTO mcp_storage_objects
		(workspace_id, instance_id, path, version, size, sha256, content_type, body_key, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now())
		ON CONFLICT (workspace_id, instance_id, path) DO NOTHING`,
		s.Workspace().ID(), o.InstanceID, o.Path, o.Version, o.Size, o.SHA256, o.ContentType, o.BodyKey)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// Replace overwrites the object at o's path when it is still at version, and
// returns the body key it held; false when it is absent or at another version.
func (StorageObjects) Replace(ctx context.Context, s db.Session, o StorageObject, version string) (string, bool, error) {
	var previous string
	err := s.Q().QueryRow(ctx, `WITH previous AS (
			SELECT body_key FROM mcp_storage_objects
			WHERE workspace_id = $1 AND instance_id = $2 AND path = $3 AND version = $4
			FOR UPDATE)
		UPDATE mcp_storage_objects o
		SET version = $5, size = $6, sha256 = $7, content_type = $8, body_key = $9, updated_at = now()
		FROM previous
		WHERE o.workspace_id = $1 AND o.instance_id = $2 AND o.path = $3
		RETURNING previous.body_key`,
		s.Workspace().ID(), o.InstanceID, o.Path, version, o.Version, o.Size, o.SHA256, o.ContentType, o.BodyKey).Scan(&previous)
	if IsNoRows(err) {
		return "", false, nil
	}
	return previous, err == nil, err
}

// Delete removes the object at path when it is at version, and returns the
// body key it held; false when it is absent or at another version.
func (StorageObjects) Delete(ctx context.Context, s db.Session, instanceID, path, version string) (string, bool, error) {
	var bodyKey string
	err := s.Q().QueryRow(ctx, `DELETE FROM mcp_storage_objects
		WHERE workspace_id = $1 AND instance_id = $2 AND path = $3 AND version = $4
		RETURNING body_key`, s.Workspace().ID(), instanceID, path, version).Scan(&bodyKey)
	if IsNoRows(err) {
		return "", false, nil
	}
	return bodyKey, err == nil, err
}

// Instances is every MCP instance, across workspaces, for the one-time import
// of objects written before the rows existed.
func (StorageObjects) Instances(ctx context.Context, q db.Querier) ([]StorageInstance, error) {
	rows, err := q.Query(ctx, `SELECT id::text, workspace_id FROM connections WHERE kind = 'mcp' ORDER BY workspace_id, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StorageInstance
	for rows.Next() {
		var i StorageInstance
		if err := rows.Scan(&i.ID, &i.WorkspaceID); err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

// Import indexes an object written before the index, unless its path is
// already indexed or its body already has a row; when the path holds another
// body, that body key is returned.
func (StorageObjects) Import(ctx context.Context, q db.Querier, workspaceID string, o StorageObject) (string, error) {
	_, err := q.Exec(ctx, `INSERT INTO mcp_storage_objects
		(workspace_id, instance_id, path, version, size, sha256, content_type, body_key, updated_at)
		SELECT $1::text, $2::text, $3::text, $4::text, $5::bigint, $6::text, $7::text, $8::text, $9::timestamptz
		WHERE NOT EXISTS (SELECT 1 FROM mcp_storage_objects
			WHERE workspace_id = $1::text AND instance_id = $2::text AND body_key = $8::text)
		ON CONFLICT (workspace_id, instance_id, path) DO NOTHING`,
		workspaceID, o.InstanceID, o.Path, o.Version, o.Size, o.SHA256, o.ContentType, o.BodyKey, o.UpdatedAt)
	if err != nil {
		return "", err
	}
	var held string
	err = q.QueryRow(ctx, `SELECT body_key FROM mcp_storage_objects
		WHERE workspace_id = $1 AND instance_id = $2 AND path = $3`, workspaceID, o.InstanceID, o.Path).Scan(&held)
	if IsNoRows(err) || held == o.BodyKey {
		return "", nil
	}
	return held, err
}

// Imported reports whether the import of objects written before the index
// is recorded.
func (StorageObjects) Imported(ctx context.Context, q db.Querier) (bool, error) {
	var done bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM mcp_storage_import)`).Scan(&done)
	return done, err
}

// RecordImport records the import of objects written before the index.
func (StorageObjects) RecordImport(ctx context.Context, q db.Querier) error {
	_, err := q.Exec(ctx, `INSERT INTO mcp_storage_import DEFAULT VALUES ON CONFLICT DO NOTHING`)
	return err
}
