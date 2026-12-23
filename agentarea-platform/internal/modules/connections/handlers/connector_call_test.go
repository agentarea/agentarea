package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/service"
)

// worldSpecs reads a connection of the world with its stored spec.
type worldSpecs struct {
	service.OpenAPIWriteStore
	w *world
}

func (s worldSpecs) Full(_ context.Context, _ db.Session, id uuid.UUID) (domain.Connection, bool, error) {
	conn, ok := s.w.conns[id]
	return conn, ok, nil
}

// A read-only call runs read-only tools and no other, the other call every
// tool but those; a tool with no hint may change something. Both kinds of
// connection hold to it, before anything reaches the connector.
func TestAConnectorCallRunsOnlyTheToolsOfItsMode(t *testing.T) {
	ws, err := scope.NewWorkspace(uuid.NewString(), "acme")
	if err != nil {
		t.Fatal(err)
	}
	c := authn.Caller{Principal: authn.Principal{UserID: "member"}, Workspace: ws}
	platform := domain.ManagedByPlatform
	conn := domain.Connection{
		ID: uuid.NewString(), Name: "Shop", Status: "active", ManagedBy: &platform,
		AvailableTools: []domain.Tool{{Name: "read"}, {Name: "plain"}, {Name: "drop"}},
		SpecContent: map[string]any{"openapi": "3.0.0", "info": map[string]any{"title": "Shop", "version": "1"}, "paths": map[string]any{
			"/items": map[string]any{
				"get":    map[string]any{"operationId": "read", "responses": map[string]any{}},
				"post":   map[string]any{"operationId": "plain", "responses": map[string]any{}},
				"delete": map[string]any{"operationId": "drop", "responses": map[string]any{}},
			},
		}},
	}
	inst := domain.Instance{ID: uuid.NewString(), Name: "Shop", ManagedBy: &platform, Tools: []any{
		map[string]any{"name": "read", "annotations": map[string]any{"readOnlyHint": true}},
		map[string]any{"name": "plain"},
		map[string]any{"name": "drop", "annotations": map[string]any{"destructiveHint": true}},
	}}
	w := &world{conns: map[uuid.UUID]domain.Connection{uuid.MustParse(conn.ID): conn}}
	ts := ConnectorToolsToolset{Svc: service.New(service.Deps{Stamps: service.NewStamps(), Verdicts: service.NewVerdicts(), DB: memDB{},
		Connections: worldConns{w}, Instances: worldInstances{w: w}, Graph: worldGraph{w}, OpenAPIWrites: worldSpecs{w: w}})}
	ctx := context.Background()
	args := json.RawMessage(`{}`)
	for kind, call := range map[string]func(string, api.CallMode) (api.ConnectorCall, error){
		"api": func(tool string, m api.CallMode) (api.ConnectorCall, error) {
			return ts.callOpenAPI(ctx, c, conn, tool, args, m)
		},
		"mcp": func(tool string, m api.CallMode) (api.ConnectorCall, error) {
			return ts.callInstance(ctx, c, inst, tool, args, m)
		},
	} {
		for _, tc := range []struct {
			tool     string
			mode     api.CallMode
			readOnly bool
		}{
			{"read", api.CallMode{}, true},
			{"read", api.CallMode{Confirm: true}, true},
			{"plain", api.CallMode{ReadOnly: true}, false},
			{"drop", api.CallMode{ReadOnly: true}, false},
			{"drop", api.CallMode{ReadOnly: true, Confirm: true}, false},
		} {
			_, err := call(tc.tool, tc.mode)
			var wrong *api.WrongCallError
			if !errors.As(err, &wrong) || wrong.ReadOnly != tc.readOnly || wrong.Tool != tc.tool || wrong.Connector != "Shop" {
				t.Errorf("%s %s %+v: %v", kind, tc.tool, tc.mode, err)
			}
		}
		if res, err := call("drop", api.CallMode{}); err != nil || !res.ConfirmationRequired {
			t.Errorf("%s: an unconfirmed destructive call: %+v %v", kind, res, err)
		}
	}
}
