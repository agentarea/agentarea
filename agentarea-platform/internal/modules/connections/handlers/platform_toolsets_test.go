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

// TestToolWritesCheckTheRoutesRelation: each connections tool that writes
// refuses a malformed id and a caller the graph denies before touching
// anything; discovery on a platform connection says no one can edit it.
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
	conns := ConnectionsToolset{Svc: svc}
	for name, call := range map[string]func(string) error{
		"update":   func(id string) error { _, err := conns.Update(ctx, c, id, []byte(`{"name":"x"}`)); return err },
		"discover": func(id string) error { _, _, err := conns.DiscoverTools(ctx, c, id); return err },
		"delete":   func(id string) error { return conns.Delete(ctx, c, id) },
	} {
		want := "Connection not found"
		if name == "discover" {
			want = service.ErrCannotEditConnection.Error()
		}
		if err := call(id); err == nil || err.Error() != want {
			t.Fatalf("%s: %v", name, err)
		}
		if err := call("jira"); err == nil || err.Error() != "connection_id must be a UUID" {
			t.Fatalf("%s malformed: %v", name, err)
		}
	}
	platform := domain.ManagedByPlatform
	managed := uuid.New()
	w.conns[managed] = domain.Connection{ID: managed.String(), ManagedBy: &platform}
	if _, _, err := conns.DiscoverTools(ctx, c, managed.String()); !errors.Is(err, service.ErrPlatformConnection) {
		t.Fatalf("platform discover: %v", err)
	}
}
