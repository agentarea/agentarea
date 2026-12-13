package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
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
		_, err := q.Exec(ctx, `WITH c AS (INSERT INTO connections (id, kind, name, workspace_id, created_by) VALUES ($1, 'mcp', 'app', $2, 'user-1') RETURNING id) INSERT INTO mcp_server_instances (id, server_spec_id, transport, json_spec) SELECT id, 'spec', 'docker', '{"storage": {"enabled": true}}' FROM c`, instanceID, ws)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = p.Global().Write(ctx, func(ctx context.Context, q db.Querier) error {
			_, err := q.Exec(ctx, `DELETE FROM connections WHERE id = $1`, instanceID)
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
	if err := p.Global().Write(ctx, func(ctx context.Context, q db.Querier) error {
		return importObjects(ctx, q, objects, "artifacts", slog.New(slog.DiscardHandler))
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
		fakeInstances{instanceID: {WorkspaceID: ws, Spec: map[string]any{"storage": map[string]any{"enabled": true}}}},
		func() bool { return true }, slog.New(slog.DiscardHandler))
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
		return importObjects(ctx, q, objects, "artifacts", slog.New(slog.DiscardHandler))
	}); err != nil {
		t.Fatalf("ImportObjects again: %v", err)
	}
	again, err := index.List(ctx, ws, instanceID, "")
	if err != nil || len(again) != 3 || again[0].Version != unquoteETag(replaced.Header.Get("ETag")) {
		t.Fatalf("a second import changed the index: %+v, %v", again, err)
	}
}

// legacyInstance is an MCP instance of a fresh workspace in the database, with
// the objects written before the index under its prefix in objects.
func legacyInstance(t *testing.T, p *db.Pools, objects *fakeStore, paths ...string) (ws, instanceID, prefix string) {
	t.Helper()
	ctx := context.Background()
	ws, instanceID = randomID(t, "ws-"), uuid.NewString()
	dropWorkspaceObjects(t, p, ws)
	err := p.Global().Write(ctx, func(ctx context.Context, q db.Querier) error {
		_, err := q.Exec(ctx, `WITH c AS (INSERT INTO connections (id, kind, name, workspace_id, created_by) VALUES ($1, 'mcp', 'app', $2, 'user-1') RETURNING id) INSERT INTO mcp_server_instances (id, server_spec_id, transport, json_spec) SELECT id, 'spec', 'docker', '{"storage": {"enabled": true}}' FROM c`, instanceID, ws)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = p.Global().Write(ctx, func(ctx context.Context, q db.Querier) error {
			_, err := q.Exec(ctx, `DELETE FROM connections WHERE id = $1`, instanceID)
			return err
		})
	})
	prefix = "workspaces/" + ws + "/apps/" + instanceID + "/"
	for _, path := range paths {
		if _, err := objects.PutObject(ctx, putInput(prefix+path, []byte(path))); err != nil {
			t.Fatal(err)
		}
	}
	return ws, instanceID, prefix
}

// forgetImport drops the record of the import, so the test's importer runs it.
func forgetImport(t *testing.T, p *db.Pools) {
	t.Helper()
	forget := func() error {
		return p.Global().Write(context.Background(), func(ctx context.Context, q db.Querier) error {
			_, err := q.Exec(ctx, `DELETE FROM mcp_storage_import`)
			return err
		})
	}
	if err := forget(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = forget() })
}

// startImporter starts i as the mcp role runs it; the test's end stops it.
func startImporter(t *testing.T, i *Importer) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- i.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("Importer.Run: %v", err)
		}
	})
}

// awaitGate waits until i reports the import done.
func awaitGate(t *testing.T, i *Importer) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !i.Imported() {
		if time.Now().After(deadline) {
			t.Fatal("the importer never opened the gate")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func runImporter(t *testing.T, i *Importer) {
	t.Helper()
	startImporter(t, i)
	awaitGate(t, i)
}

func TestTheImporterOpensTheGateOnceTheObjectsAreIndexed(t *testing.T) {
	p := testPools(t)
	forgetImport(t, p)
	objects := newFakeStore()
	versioned := "app.sqlite@" + strings.Repeat("ab", 16)
	ws, instanceID, prefix := legacyInstance(t, p, objects, "app.sqlite", versioned)

	importer := NewImporter(p, objects, "artifacts", slog.New(slog.DiscardHandler))
	if importer.Imported() {
		t.Fatal("the gate is open before the import ran")
	}
	runImporter(t, importer)

	listed, err := NewIndex(p).List(context.Background(), ws, instanceID, "")
	if err != nil || len(listed) != 1 || listed[0].Path != "app.sqlite" || listed[0].BodyKey != prefix+"app.sqlite" {
		t.Fatalf("indexed %+v, %v; want app.sqlite alone, the body the API wrote left out", listed, err)
	}

	if _, err := objects.PutObject(context.Background(), putInput(prefix+"later.sqlite", []byte("later"))); err != nil {
		t.Fatal(err)
	}
	runImporter(t, NewImporter(p, objects, "artifacts", slog.New(slog.DiscardHandler)))
	if _, found, err := NewIndex(p).Get(context.Background(), ws, instanceID, "later.sqlite"); err != nil || found {
		t.Fatalf("a second process ran the recorded import again: found %v, %v", found, err)
	}
}

func TestImportersOfSeveralProcessesIndexOnce(t *testing.T) {
	p := testPools(t)
	forgetImport(t, p)
	objects := newFakeStore()
	ws, instanceID, _ := legacyInstance(t, p, objects, "app.sqlite")

	importers := make([]*Importer, 4)
	for n := range importers {
		importers[n] = NewImporter(p, objects, "artifacts", slog.New(slog.DiscardHandler))
		startImporter(t, importers[n])
	}
	for _, i := range importers {
		awaitGate(t, i)
	}
	listed, err := NewIndex(p).List(context.Background(), ws, instanceID, "")
	if err != nil || len(listed) != 1 {
		t.Fatalf("indexed %+v, %v; want one row", listed, err)
	}
}

func TestAnObjectShadowedByANewerRowIsReported(t *testing.T) {
	p := testPools(t)
	forgetImport(t, p)
	objects := newFakeStore()
	ws, instanceID, prefix := legacyInstance(t, p, objects, "app.sqlite")
	newer := prefix + "app.sqlite@" + strings.Repeat("cd", 16)
	if created, err := NewIndex(p).Create(context.Background(), ws, Object{
		InstanceID: instanceID, Path: "app.sqlite", Version: strings.Repeat("cd", 16), Size: 5,
		SHA256: strings.Repeat("0", 64), ContentType: "application/vnd.sqlite3", BodyKey: newer,
	}); err != nil || !created {
		t.Fatalf("create the newer row: %v %v", created, err)
	}

	var logged bytes.Buffer
	runImporter(t, NewImporter(p, objects, "artifacts", slog.New(slog.NewTextHandler(&logged, nil))))

	if o, _, err := NewIndex(p).Get(context.Background(), ws, instanceID, "app.sqlite"); err != nil || o.BodyKey != newer {
		t.Fatalf("row = %+v, %v; want the newer row kept", o, err)
	}
	if !strings.Contains(logged.String(), "level=WARN") || !strings.Contains(logged.String(), prefix+"app.sqlite") {
		t.Fatalf("the shadowed object was not reported:\n%s", logged.String())
	}
}
