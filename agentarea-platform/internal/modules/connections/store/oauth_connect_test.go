package store

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
)

func TestOAuthConnectWrites(t *testing.T) {
	ctx := context.Background()
	pool := openPool(t)
	s, other := workspace(t, pool), workspace(t, pool)
	conn := insertConnection(t, pool, s, "pending", nil, "[]")
	if _, err := pool.Exec(ctx, `UPDATE openapi_connections SET status = 'pending' WHERE id = $1`, conn); err != nil {
		t.Fatal(err)
	}
	o := OAuthConnect{}
	now := time.Now()
	id := uuid.New()
	a, err := o.InsertOwnedAuth(ctx, s, id, "u1", domain.AuthConfigNew{Name: "openapi-oauth-x", AuthType: "oauth2",
		Config: map[string]any{"token_url": "https://t"}}, conn, now)
	if err != nil {
		t.Fatal(err)
	}
	if a.ConnectionID == nil || *a.ConnectionID != conn.String() {
		t.Fatalf("owned auth = %+v", a)
	}
	if kind, err := o.AttachConnectionAuth(ctx, other, conn, id, now); err != nil || kind != "" {
		t.Fatalf("another workspace attached: kind=%q err=%v", kind, err)
	}
	if kind, err := o.AttachConnectionAuth(ctx, s, conn, id, now); err != nil || kind != "openapi" {
		t.Fatalf("attach kind=%q err=%v", kind, err)
	}
	var status string
	var auth uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT o.status, c.auth_config_id FROM openapi_connections o JOIN connections c ON c.id = o.id WHERE o.id = $1`, conn).Scan(&status, &auth); err != nil {
		t.Fatal(err)
	}
	if status != "active" || auth != id {
		t.Fatalf("connection status=%s auth=%s", status, auth)
	}

	// An MCP server signs in through the same write (ADR-0071: one OAuth target).
	mcp := uuid.New()
	if _, err := pool.Exec(ctx, `WITH c AS (INSERT INTO connections (id, kind, name, workspace_id, created_by) VALUES ($1, 'mcp', 'srv', $2, 'u1') RETURNING id)
		INSERT INTO mcp_server_instances (id, server_spec_id, transport) SELECT id, 'spec', 'url' FROM c`, mcp, s.Workspace().ID()); err != nil {
		t.Fatal(err)
	}
	if kind, err := o.AttachConnectionAuth(ctx, s, mcp, id, now); err != nil || kind != "mcp" {
		t.Fatalf("attach MCP kind=%q err=%v", kind, err)
	}
	if err := pool.QueryRow(ctx, `SELECT auth_config_id FROM connections WHERE id = $1`, mcp).Scan(&auth); err != nil || auth != id {
		t.Fatalf("MCP server auth=%s err=%v", auth, err)
	}
}
