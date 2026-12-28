package app

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	identityservice "github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/service"
	identitystore "github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/store"
	runsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	authnstore "github.com/agentarea/agentarea/agentarea-platform/internal/profiles/cluster/authn/store"
)

// storedArchives is authn.Archives as the cluster profile reads it, over the test's database.
type storedArchives struct{ d db.Database }

func (a storedArchives) ArchivedWorkspaces(ctx context.Context, ids []string) (out []string, err error) {
	err = a.d.Global().Write(ctx, func(ctx context.Context, q db.Querier) error {
		out, err = authnstore.New(q).ArchivedWorkspaces(ctx, ids)
		return err
	})
	return out, err
}

func TestArchivingAWorkspaceStopsItsWorkUntilItIsRestored(t *testing.T) {
	r := newRemoval(t)
	ctx := context.Background()
	svc := identityservice.New(identityservice.Deps{DB: r.d, Store: identitystore.Store{}, Graph: r.graph, Reader: r.graph}, nil)
	admission := coreDeps{Archives: storedArchives{r.d}}.admission()
	admit := func() error {
		return admission.Admit(ctx, r.ws.ID(), func(context.Context, []string) (int, error) { return 0, nil })
	}
	if err := admit(); err != nil {
		t.Fatalf("a workspace in use: %v", err)
	}

	if _, err := svc.ArchiveWorkspace(ctx, r.owner.Principal, "acme"); err != nil {
		t.Fatal(err)
	}
	r.relay(t)
	if got := r.scalar(t, `SELECT status FROM tasks WHERE id = $1`, r.run); got != "cancelled" || !slices.Contains(r.workflow.ids, "wf-bob") {
		t.Fatalf("run %s, workflows cancelled %v", got, r.workflow.ids)
	}
	if f := r.fire(t); f.Outcome != "skipped" || len(r.tasks.req) != 0 {
		t.Fatalf("a trigger fired in an archived workspace: %+v %+v", f, r.tasks.req)
	}
	var refused *runsapi.TaskRefusal
	if err := admit(); !errors.As(err, &refused) || refused.Code != authn.CodeWorkspaceArchived {
		t.Fatalf("a task was admitted: %v", err)
	}
	if got, err := svc.ListWorkspaces(ctx, r.owner.Principal); err != nil || len(got) != 0 {
		t.Fatalf("listed %+v %v", got, err)
	}

	if _, err := svc.RestoreWorkspace(ctx, r.owner.Principal, r.ws.ID()); err != nil {
		t.Fatal(err)
	}
	if got := r.scalar(t, `SELECT is_active::text FROM triggers WHERE id = $1`, r.trigger); got != "true" {
		t.Fatal("archiving switched the trigger off for good")
	}
	if f := r.fire(t); f.Outcome != "reacted" || len(r.tasks.req) != 1 {
		t.Fatalf("restored, the trigger did not fire: %+v", f)
	}
	if err := admit(); err != nil {
		t.Fatalf("restored: %v", err)
	}
	if got, err := svc.ArchivedWorkspaces(ctx, r.owner.Principal); err != nil || len(got) != 0 {
		t.Fatalf("still archived: %+v %v", got, err)
	}
}

// A workspace restored before the relay came to its archiving keeps its runs.
func TestARestoreBeforeTheRelayKeepsTheRuns(t *testing.T) {
	r := newRemoval(t)
	ctx := context.Background()
	svc := identityservice.New(identityservice.Deps{DB: r.d, Store: identitystore.Store{}, Graph: r.graph, Reader: r.graph}, nil)
	if _, err := svc.ArchiveWorkspace(ctx, r.owner.Principal, "acme"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RestoreWorkspace(ctx, r.owner.Principal, "acme"); err != nil {
		t.Fatal(err)
	}
	r.relay(t)
	if got := r.scalar(t, `SELECT status FROM tasks WHERE id = $1`, r.run); got != "running" {
		t.Fatalf("run %s", got)
	}
}
