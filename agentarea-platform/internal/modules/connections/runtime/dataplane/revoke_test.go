package dataplane

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/workload"
)

type ownedBackend struct {
	fakeBackend
	owned     map[string][]string
	deleteErr map[string]error
}

func (l *ownedBackend) Instances(_ context.Context, label, value string) ([]string, error) {
	if label != OwnerLabel {
		return nil, errors.New("listed by another label")
	}
	return l.owned[value], nil
}

func (l *ownedBackend) Delete(ctx context.Context, id string) error {
	if err := l.deleteErr[id]; err != nil {
		return err
	}
	return l.fakeBackend.Delete(ctx, id)
}

func TestARevokedMachineRemovesEveryWorkloadItCreatedAndNamesThem(t *testing.T) {
	var logs bytes.Buffer
	b := &ownedBackend{owned: map[string][]string{"agent-1": {"i-1", "i-2"}, "agent-2": {"other"}}}
	removed, err := RemoveOwned(context.Background(), b, "agent-1", slog.New(slog.NewTextHandler(&logs, nil)))
	if err != nil || !slices.Equal(removed, []string{"i-1", "i-2"}) || !slices.Equal(b.deleted, []string{"i-1", "i-2"}) {
		t.Fatalf("removed %v deleted %v err %v", removed, b.deleted, err)
	}
	for _, id := range removed {
		if !strings.Contains(logs.String(), "instance_id="+id) {
			t.Fatalf("%s removed without a log line: %s", id, logs.String())
		}
	}
}

func TestAWorkloadThatWouldNotGoIsReportedAndTheRestStillGo(t *testing.T) {
	stuck := errors.New("daemon refused")
	b := &ownedBackend{owned: map[string][]string{"agent-1": {"i-1", "i-2"}}, deleteErr: map[string]error{"i-1": stuck}}
	removed, err := RemoveOwned(context.Background(), b, "agent-1", quiet())
	if !errors.Is(err, stuck) || !strings.Contains(err.Error(), "i-1") || !slices.Equal(removed, []string{"i-2"}) {
		t.Fatalf("removed %v err %v", removed, err)
	}
}

func TestABackendThatCannotListCannotClaimItRemovedEverything(t *testing.T) {
	if _, err := RemoveOwned(context.Background(), &fakeBackend{instances: map[string]workload.Status{}}, "agent-1", quiet()); err == nil {
		t.Fatal("no error")
	}
}
