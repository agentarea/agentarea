package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
)

// Platform is the operator's writes of platform connections.
type Platform struct{}

// DeclareMCP upserts the instance in the session's workspace: its connections
// row and its mcp_server_instances detail. verification, when set, replaces the
// row's and clears its tools.
func (Platform) DeclareMCP(ctx context.Context, s db.Session, d api.DeclaredMCP, jsonSpec, verification []byte, createdBy string, now time.Time) error {
	var exists bool
	if err := s.Q().QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM mcp_server_instances WHERE id = $1)`, d.InstanceID).Scan(&exists); err != nil {
		return err
	}
	ws := s.Workspace().ID()
	if !exists {
		_, err := s.Q().Exec(ctx, `WITH c AS (
				INSERT INTO connections (id, workspace_id, kind, name, description, created_by, managed_by, created_at, updated_at)
				VALUES ($1, $6, 'mcp', $3, $4, $7, 'platform', $8, $8) RETURNING id)
			INSERT INTO mcp_server_instances (id, server_spec_id, transport, json_spec, network_scope)
			SELECT c.id, $2, 'url', $5::jsonb, 'private' FROM c`,
			d.InstanceID, d.ServerID, d.Name, d.Description, jsonSpec, ws, createdBy, naive(now))
		return err
	}
	if verification != nil {
		_, err := s.Q().Exec(ctx, `WITH c AS (
				UPDATE connections SET name = $3, description = $4, managed_by = 'platform', updated_at = $7
				WHERE id = $1 AND workspace_id = $8 AND kind = 'mcp' RETURNING id)
			UPDATE mcp_server_instances i SET server_spec_id = $2, transport = 'url', json_spec = $5::jsonb,
				verification = $6::jsonb, tools = NULL
			FROM c WHERE i.id = c.id`,
			d.InstanceID, d.ServerID, d.Name, d.Description, jsonSpec, verification, naive(now), ws)
		return err
	}
	_, err := s.Q().Exec(ctx, `WITH changed AS (
			SELECT c.id FROM connections c JOIN mcp_server_instances i ON i.id = c.id
			WHERE c.id = $1 AND c.workspace_id = $7 AND c.kind = 'mcp'
			  AND (i.server_spec_id, c.name, c.description, i.transport, i.json_spec, c.managed_by)
			      IS DISTINCT FROM ($2::varchar, $3::varchar, $4::text, 'url'::varchar, $5::jsonb, 'platform'::varchar)),
		c AS (
			UPDATE connections SET name = $3, description = $4, managed_by = 'platform', updated_at = $6
			FROM changed WHERE connections.id = changed.id RETURNING connections.id)
		UPDATE mcp_server_instances i SET server_spec_id = $2, transport = 'url', json_spec = $5::jsonb
		FROM c WHERE i.id = c.id`,
		d.InstanceID, d.ServerID, d.Name, d.Description, jsonSpec, naive(now), ws)
	return err
}

// DeclareOpenAPI upserts the connection in the session's workspace: its
// connections row and its openapi_connections detail.
func (Platform) DeclareOpenAPI(ctx context.Context, s db.Session, d api.DeclaredOpenAPI, spec, tools, headers []byte, createdBy string, now time.Time) error {
	ws := s.Workspace().ID()
	var id uuid.UUID
	err := s.Q().QueryRow(ctx, `SELECT id FROM openapi_connections WHERE id = $1`, d.ID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		_, err = s.Q().Exec(ctx, `WITH c AS (
				INSERT INTO connections (id, workspace_id, kind, name, description, created_by, managed_by, created_at, updated_at)
				VALUES ($1, $10, 'openapi', $2, $3, $11, 'platform', $12, $12) RETURNING id)
			INSERT INTO openapi_connections (id, spec_url, spec_content, base_url, registry_item_id, available_tools,
				custom_headers, allowed_auth_origins, status)
			SELECT c.id, $4, $5::jsonb, $6, $7, $8::jsonb, $9::json, NULL, 'active' FROM c`,
			d.ID, d.Name, d.Description, d.SpecURL, spec, d.BaseURL, d.RegistryItemID, tools, headers, ws, createdBy, naive(now))
		return err
	}
	if err != nil {
		return err
	}
	_, err = s.Q().Exec(ctx, `WITH changed AS (
			SELECT c.id FROM connections c JOIN openapi_connections o ON o.id = c.id
			WHERE c.id = $1 AND c.workspace_id = $11 AND c.kind = 'openapi'
			  AND (c.name, c.description, o.spec_url, o.spec_content, o.base_url, o.registry_item_id,
			       o.available_tools, o.custom_headers::jsonb, o.allowed_auth_origins::jsonb, o.status, c.managed_by)
			      IS DISTINCT FROM ($2::varchar, $3::text, $4::text, $5::jsonb, $6::varchar, $7::uuid, $8::jsonb, $9::jsonb,
			                        NULL::jsonb, 'active'::varchar, 'platform'::varchar)),
		c AS (
			UPDATE connections SET name = $2, description = $3, managed_by = 'platform', updated_at = $10
			FROM changed WHERE connections.id = changed.id RETURNING connections.id)
		UPDATE openapi_connections o SET spec_url = $4, spec_content = $5::jsonb, base_url = $6, registry_item_id = $7,
			available_tools = $8::jsonb, custom_headers = $9::json, allowed_auth_origins = NULL, status = 'active'
		FROM c WHERE o.id = c.id`,
		d.ID, d.Name, d.Description, d.SpecURL, spec, d.BaseURL, d.RegistryItemID, tools, headers, naive(now), ws)
	return err
}
