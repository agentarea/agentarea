package store

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/schema"
)

func session(t *testing.T) (*pgxpool.Pool, db.Session, db.Session) {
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
	_ = sqlDB.Close()
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	mk := func() db.Session {
		ws, err := scope.NewWorkspace(uuid.NewString(), "ws-"+uuid.NewString()[:8])
		if err != nil {
			t.Fatal(err)
		}
		return db.NewSession(ws, pool)
	}
	return pool, mk(), mk()
}

func TestLookupSeesTheWorkspaceAndPlatformInstances(t *testing.T) {
	ctx := context.Background()
	pool, s, other := session(t)
	own, platform := uuid.New(), uuid.New()
	insert := `WITH c AS (INSERT INTO connections (id, kind, name, workspace_id, created_by, managed_by) VALUES ($1, 'mcp', $2, $3, 'u', $4) RETURNING id) INSERT INTO mcp_server_instances (id, server_spec_id, transport) SELECT id, 'spec', 'url' FROM c`
	if _, err := pool.Exec(ctx, insert, own, "Own", s.Workspace().ID(), "user"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, insert, platform, "Shared", other.Workspace().ID(), "platform"); err != nil {
		t.Fatal(err)
	}
	var l Lookup
	if ok, _ := l.MCPInstanceExists(ctx, other, own); ok {
		t.Fatal("another workspace sees the instance")
	}
	names, err := l.MCPInstanceNames(ctx, s, []uuid.UUID{own, platform})
	if err != nil || names[own] != "Own" || names[platform] != "Shared" {
		t.Fatalf("names %v %v", names, err)
	}
}

// A connection of either kind answers with its kind; another workspace's does not answer.
func TestConnectionRefsNameBothKinds(t *testing.T) {
	ctx := context.Background()
	pool, s, other := session(t)
	mcp, api, foreign := uuid.New(), uuid.New(), uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`WITH c AS (INSERT INTO connections (id, kind, name, workspace_id, created_by) VALUES ($1, 'mcp', 'GitHub', $2, 'u') RETURNING id)
			INSERT INTO mcp_server_instances (id, server_spec_id, transport) SELECT id, 'spec', 'url' FROM c`, []any{mcp, s.Workspace().ID()}},
		{`WITH c AS (INSERT INTO connections (id, kind, name, workspace_id, created_by) VALUES ($1, 'openapi', 'Petstore', $2, 'u') RETURNING id)
			INSERT INTO openapi_connections (id, base_url) SELECT id, 'https://pets.test' FROM c`, []any{api, s.Workspace().ID()}},
		{`WITH c AS (INSERT INTO connections (id, kind, name, workspace_id, created_by) VALUES ($1, 'openapi', 'Theirs', $2, 'u') RETURNING id)
			INSERT INTO openapi_connections (id, base_url) SELECT id, 'https://x.test' FROM c`, []any{foreign, other.Workspace().ID()}},
	} {
		if _, err := pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	got, err := Lookup{}.ConnectionRefs(ctx, s, []uuid.UUID{mcp, api, foreign})
	if err != nil || len(got) != 2 || got[mcp] != (ConnectionRef{Name: "GitHub", Kind: "mcp"}) || got[api] != (ConnectionRef{Name: "Petstore", Kind: "openapi"}) {
		t.Fatalf("refs %v %v", got, err)
	}
}

// A name binds within its kind: an API connection named like an MCP server is
// not one of the MCP servers of that name (ADR-0071).
func TestConnectionsNamedKeepsToItsKind(t *testing.T) {
	ctx := context.Background()
	pool, s, _ := session(t)
	mcp, api := uuid.New(), uuid.New()
	if _, err := pool.Exec(ctx, `WITH c AS (INSERT INTO connections (id, kind, name, workspace_id, created_by) VALUES ($1, 'mcp', 'crm', $2, 'u') RETURNING id)
		INSERT INTO mcp_server_instances (id, server_spec_id, transport) SELECT id, 'spec', 'url' FROM c`, mcp, s.Workspace().ID()); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `WITH c AS (INSERT INTO connections (id, kind, name, workspace_id, created_by) VALUES ($1, 'openapi', 'crm', $2, 'u') RETURNING id)
		INSERT INTO openapi_connections (id, base_url) SELECT id, 'https://crm.test' FROM c`, api, s.Workspace().ID()); err != nil {
		t.Fatal(err)
	}
	var l Lookup
	for kind, want := range map[string][]uuid.UUID{"mcp": {mcp}, "openapi": {api}, "": {api, mcp}} {
		got, err := l.ConnectionsNamed(ctx, s, "crm", kind)
		if err != nil || len(got) != len(want) {
			t.Fatalf("%q: %+v %v", kind, got, err)
		}
		for _, id := range want {
			found := false
			for _, g := range got {
				found = found || g.ID == id
			}
			if !found {
				t.Fatalf("%q: %v missing from %+v", kind, id, got)
			}
		}
	}
}
