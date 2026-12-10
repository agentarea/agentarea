package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/projects/domain"
)

type fileActivity map[string]time.Time

func (f fileActivity) LastChanges(_ context.Context, _ scope.Workspace, prefixes []string) (map[string]time.Time, error) {
	out := map[string]time.Time{}
	for _, p := range prefixes {
		if at, ok := f[p]; ok {
			out[p] = at
		}
	}
	return out, nil
}

func TestLastActivityDatesEachFolderByItsFiles(t *testing.T) {
	ws, err := scope.NewWorkspace(uuid.NewString(), "acme")
	if err != nil {
		t.Fatal(err)
	}
	busy, quiet := uuid.NewString(), uuid.NewString()
	at := time.Date(2026, 12, 7, 14, 0, 0, 0, time.UTC)
	svc := New(Deps{Activity: fileActivity{"projects/" + busy + "/": at}})

	got, err := svc.LastActivity(context.Background(), ws, []domain.Project{{ID: busy}, {ID: quiet}})
	if err != nil {
		t.Fatal(err)
	}
	if !got[busy].Equal(at) {
		t.Fatalf("busy folder = %v, want %v", got[busy], at)
	}
	if _, ok := got[quiet]; ok {
		t.Fatalf("a folder without files is dated: %v", got)
	}
}

func TestLastActivityWithoutTheFileStoreIsEmpty(t *testing.T) {
	ws, err := scope.NewWorkspace(uuid.NewString(), "acme")
	if err != nil {
		t.Fatal(err)
	}
	got, err := New(Deps{}).LastActivity(context.Background(), ws, []domain.Project{{ID: uuid.NewString()}})
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v", got, err)
	}
}
