package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/schema"
)

// testPools is the database AGENTAREA_DB_TEST_URL names, migrated; the test
// is skipped without one.
func testPools(t *testing.T) *db.Pools {
	t.Helper()
	dsn := os.Getenv("AGENTAREA_DB_TEST_URL")
	if dsn == "" {
		t.Skip("AGENTAREA_DB_TEST_URL is not set")
	}
	sqlDB, err := schema.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if err := schema.Migrate(context.Background(), sqlDB, schema.Core()); err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}
	password, _ := u.User.Password()
	p, err := db.Open(context.Background(), db.Config{
		Host: u.Hostname(), Port: port, Name: u.Path[1:], User: u.User.Username(), Password: password,
		SSLMode: u.Query().Get("sslmode"), PoolSize: 20, PoolTimeout: 5 * time.Second,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

func dropWorkspaceObjects(t *testing.T, p *db.Pools, workspaceID string) {
	t.Helper()
	t.Cleanup(func() {
		err := p.Global().Write(context.Background(), func(ctx context.Context, q db.Querier) error {
			_, err := q.Exec(ctx, `DELETE FROM mcp_storage_objects WHERE workspace_id = $1`, workspaceID)
			return err
		})
		if err != nil {
			t.Errorf("drop the test's MCP storage rows: %v", err)
		}
	})
}

func TestImportIndexesObjectsWrittenBeforeTheIndex(t *testing.T) {
	p := testPools(t)
	ctx := context.Background()
	ws, instanceID := randomID(t, "ws-"), uuid.NewString()
	dropWorkspaceObjects(t, p, ws)
	err := p.Global().Write(ctx, func(ctx context.Context, q db.Querier) error {
		_, err := q.Exec(ctx, `INSERT INTO mcp_server_instances (id, server_spec_id, name, workspace_id, created_by, transport, json_spec)
			VALUES ($1, 'spec', 'app', $2, 'user-1', 'docker', '{"storage": {"enabled": true}}')`, instanceID, ws)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = p.Global().Write(ctx, func(ctx context.Context, q db.Querier) error {
			_, err := q.Exec(ctx, `DELETE FROM mcp_server_instances WHERE id = $1`, instanceID)
			return err
		})
	})

	objects := newFakeStore()
	prefix := "workspaces/" + ws + "/apps/" + instanceID + "/"
	for _, path := range []string{"app.sqlite", "b/1", "b/2"} {
		if _, err := objects.PutObject(ctx, putInput(prefix+path, []byte(path))); err != nil {
			t.Fatal(err)
		}
	}
	legacyETag := objects.objects[prefix+"app.sqlite"].etag
	open := func(context.Context) (ObjectStore, string, error) { return objects, "artifacts", nil }
	if err := p.Global().Write(ctx, func(ctx context.Context, q db.Querier) error {
		return ImportObjects(ctx, q, open, slog.New(slog.DiscardHandler))
	}); err != nil {
		t.Fatalf("ImportObjects: %v", err)
	}

	index := NewIndex(p)
	listed, err := index.List(ctx, ws, instanceID, "")
	if err != nil || len(listed) != 3 {
		t.Fatalf("indexed %+v, %v; want the three objects", listed, err)
	}
	o := listed[0]
	digest := sha256.Sum256([]byte("app.sqlite"))
	if o.Path != "app.sqlite" || quoteETag(o.Version) != legacyETag || o.BodyKey != prefix+"app.sqlite" ||
		o.Size != int64(len("app.sqlite")) || o.SHA256 != hex.EncodeToString(digest[:]) || o.ContentType != "application/octet-stream" {
		t.Fatalf("indexed %+v", o)
	}

	h := &harness{t: t, store: objects, index: index, ws: ws}
	handler, err := NewHandler(testSecret(), "artifacts", objects, index,
		fakeInstances{instanceID: {WorkspaceID: ws, Spec: map[string]any{"storage": map[string]any{"enabled": true}}}}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	h.server = newServer(t, handler)
	h.token = sign(t, testSecret(), ws, instanceID)
	read := h.doAt(instanceID, http.MethodGet, "/objects/app.sqlite", nil, nil)
	expectStatus(t, read, http.StatusOK)
	if body, _ := io.ReadAll(read.Body); string(body) != "app.sqlite" || read.Header.Get("ETag") != legacyETag {
		t.Fatalf("GET = %q etag %q, want the legacy object at its S3 ETag %q", body, read.Header.Get("ETag"), legacyETag)
	}
	replaced := h.doAt(instanceID, http.MethodPut, "/objects/app.sqlite", []byte("v2"), map[string]string{"If-Match": legacyETag})
	expectStatus(t, replaced, http.StatusOK)
	if _, ok := objects.objects[prefix+"app.sqlite"]; ok {
		t.Fatal("the legacy body outlived the write that replaced it")
	}

	if err := p.Global().Write(ctx, func(ctx context.Context, q db.Querier) error {
		return ImportObjects(ctx, q, open, slog.New(slog.DiscardHandler))
	}); err != nil {
		t.Fatalf("ImportObjects again: %v", err)
	}
	again, err := index.List(ctx, ws, instanceID, "")
	if err != nil || len(again) != 3 || again[0].Version != unquoteETag(replaced.Header.Get("ETag")) {
		t.Fatalf("a second import changed the index: %+v, %v", again, err)
	}
}
