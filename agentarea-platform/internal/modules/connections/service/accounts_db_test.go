package service

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/store"
)

// The whole way of two customers through the real tables.
func TestCustomersAccountsOnTheRealTables(t *testing.T) {
	tables := newInstFixture(t)
	f := newAccountFixture(t)
	ctx := context.Background()
	f.caller.Workspace = tables.c.Workspace

	c := f.accounts.conns.rows[f.conn]
	template := f.auth.rows[f.template]
	globalExec(t, tables.pools, `INSERT INTO mcp_auth_configs (id, workspace_id, created_by, auth_type, config, secret_key, name) VALUES ($1, $2, 'owner', 'oauth2', $3, $4, 't')`,
		f.template, tables.c.Workspace.ID(), template.Config, *template.SecretKey)
	globalExec(t, tables.pools, `INSERT INTO registry_items (id, registry_id, external_id, name, registry_type, registry_priority, registry_active)
		SELECT $1::uuid, id, $1::uuid::text, 'Video', registry_type, 0, true FROM registries LIMIT 1`, *c.RegistryItemID)
	globalExec(t, tables.pools, `WITH c AS (INSERT INTO connections (id, kind, workspace_id, created_by, name, auth_config_id) VALUES ($1, 'openapi', $2, 'owner', 'Video', $3) RETURNING id)
		INSERT INTO openapi_connections (id, base_url, registry_item_id, spec_content, available_tools, status) SELECT id, $4, $5, $6, '[]', 'active' FROM c`,
		f.conn, tables.c.Workspace.ID(), f.template, c.BaseURL, *c.RegistryItemID,
		`{"openapi":"3.0.0","info":{"title":"V","version":"1"},"paths":{"/videos":{"post":{"operationId":"videos_insert"}},"/me":{"get":{"operationId":"me"}}}}`)

	d := f.svc.d
	d.DB, d.Auth, d.OAuthStore = tables.pools, store.Auth{}, store.OAuthConnect{}
	d.Connections, d.OpenAPIWrites, d.Accounts = store.OpenAPI{}, store.OpenAPI{}, store.Accounts{}
	f.svc = New(d)
	f.customers(t)
	anna := f.connect(t, "anna", "annas-channel")
	boris := f.connect(t, "boris", "boriss-channel")
	for _, who := range []string{"anna", "boris"} {
		if r := f.post(who); !r.Success {
			t.Fatalf("%s: %+v", who, r)
		}
	}
	if want := []string{"annas-channel", "boriss-channel"}; !slices.Equal(f.video.posted, want) {
		t.Fatalf("posted to %v, want %v", f.video.posted, want)
	}
	if r := f.post("anna", boris.ID); r.Success || !strings.HasPrefix(r.Error, domain.AccountCodeRefused) {
		t.Fatalf("anna's task named boris's account: %+v", r)
	}
	if err := f.svc.DeleteAccount(ctx, f.caller, f.conn, uuid.MustParse(anna.ID)); err != nil {
		t.Fatal(err)
	}
	if r := f.post("anna"); r.Success || !strings.HasPrefix(r.Error, domain.AccountCodeNone) {
		t.Fatalf("after disconnecting: %+v", r)
	}
	left, err := f.svc.ListAccounts(ctx, f.caller, f.conn, nil)
	if err != nil || len(left.Items) != 1 || left.Items[0].ID != boris.ID || left.Items[0].Label == nil || *left.Items[0].Label != "Channel of boriss-channel" {
		t.Fatalf("left %+v, %v", left, err)
	}
	if len(f.video.posted) != 2 {
		t.Fatalf("a refused call reached the service: %v", f.video.posted)
	}
}
