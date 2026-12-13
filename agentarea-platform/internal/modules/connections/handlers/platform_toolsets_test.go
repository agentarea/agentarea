package handlers

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/service"
)

// TestToolWritesCheckTheRoutesRelation: each @requires tool refuses a
// malformed id and a caller the graph denies before touching anything; an
// OpenAPI edit says who can grant it, or that no one can on a platform one.
func TestToolWritesCheckTheRoutesRelation(t *testing.T) {
	ws, err := scope.NewWorkspace(uuid.NewString(), "acme")
	if err != nil {
		t.Fatal(err)
	}
	c := authn.Caller{Principal: authn.Principal{UserID: "member"}, Workspace: ws}
	w := &world{allow: false, conns: map[uuid.UUID]domain.Connection{}}
	svc := service.New(service.Deps{Stamps: service.NewStamps(), Verdicts: service.NewVerdicts(), DB: memDB{},
		Connections: worldConns{w}, Instances: worldInstances{w: w}, Graph: worldGraph{w}})
	ctx := context.Background()
	id := uuid.NewString()
	w.conns[uuid.MustParse(id)] = domain.Connection{ID: id, CreatedBy: "someone-else"}
	openapi := OpenAPIToolset{Svc: svc}
	mcp := MCPServersToolset{Svc: svc}
	for name, call := range map[string]func(string) error{
		"openapi update":   func(id string) error { _, err := openapi.Update(ctx, c, id, []byte(`{"name":"x"}`)); return err },
		"openapi discover": func(id string) error { _, err := openapi.DiscoverTools(ctx, c, id); return err },
		"openapi delete":   func(id string) error { _, err := openapi.Delete(ctx, c, id); return err },
		"mcp update":       func(id string) error { _, err := mcp.Update(ctx, c, id, []byte(`{"name":"x"}`)); return err },
		"mcp delete":       func(id string) error { _, err := mcp.Delete(ctx, c, id); return err },
		"mcp verify":       func(id string) error { _, _, err := mcp.Verify(ctx, c, id); return err },
	} {
		want := "Permission denied"
		if name == "openapi update" || name == "openapi discover" {
			want = service.ErrCannotEditConnection.Error()
		}
		if err := call(id); err == nil || err.Error() != want {
			t.Fatalf("%s: %v", name, err)
		}
		param := "instance_id"
		if name[:7] == "openapi" {
			param = "connection_id"
		}
		if err := call("jira"); err == nil || err.Error() != param+" must be a UUID" {
			t.Fatalf("%s malformed: %v", name, err)
		}
	}
	platform := domain.ManagedByPlatform
	managed := uuid.New()
	w.conns[managed] = domain.Connection{ID: managed.String(), ManagedBy: &platform}
	if _, err := openapi.Update(ctx, c, managed.String(), []byte(`{"name":"x"}`)); !errors.Is(err, service.ErrPlatformConnection) {
		t.Fatalf("platform update: %v", err)
	}
}
