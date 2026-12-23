package schema

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

// A client that had tools_call turned off gets tools_call_read turned off
// with it; no other client changes.
func TestAClientWithoutConnectorCallsGainsNone(t *testing.T) {
	d := freshDB(t)
	ctx := context.Background()
	before := Core()
	before.UpTo = 37
	if err := Migrate(ctx, d, before); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		toolset   string
		off, want any
	}{
		{"agentarea/tools", `["call"]`, `["call", "call_read"]`},
		{"agentarea/tools", `["search", "call"]`, `["search", "call", "call_read"]`},
		{"agentarea/tools", `["search"]`, `["search"]`},
		{"agentarea/tools", `null`, `null`},
		{"agentarea/tools", nil, nil},
		{"agentarea/runs", `["call"]`, `["call"]`},
	}
	ids := make([]string, len(cases))
	for i, tc := range cases {
		ids[i] = uuid.NewString()
		if _, err := d.ExecContext(ctx, `INSERT INTO clients (id, created_at, updated_at, workspace_id, created_by, name) VALUES ($1, now(), now(), 'ws', 'u1', $2)`, ids[i], "client"); err != nil {
			t.Fatal(err)
		}
		if _, err := d.ExecContext(ctx, `INSERT INTO client_platform_toolsets (client_id, toolset, disabled_methods) VALUES ($1, $2, $3)`, ids[i], tc.toolset, tc.off); err != nil {
			t.Fatal(err)
		}
	}
	if err := Migrate(ctx, d, Core()); err != nil {
		t.Fatal(err)
	}
	for i, tc := range cases {
		var same bool
		var got *string
		if err := d.QueryRowContext(ctx, `SELECT disabled_methods::text, disabled_methods::jsonb IS NOT DISTINCT FROM $2::jsonb
			FROM client_platform_toolsets WHERE client_id = $1`, ids[i], tc.want).Scan(&got, &same); err != nil {
			t.Fatal(err)
		}
		if !same {
			t.Errorf("%s %v: got %v, want %v", tc.toolset, tc.off, got, tc.want)
		}
	}
}
