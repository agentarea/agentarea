package app

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/workload"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/domain"
)

type machineWorkloads struct {
	running map[string][]string
	deleted []string
}

func (m *machineWorkloads) Create(context.Context, workload.Spec) (workload.Status, error) {
	return workload.Status{}, errors.New("a revoked machine starts nothing")
}

func (m *machineWorkloads) Delete(_ context.Context, id string) error {
	m.deleted = append(m.deleted, id)
	return nil
}

func (m *machineWorkloads) Status(context.Context, string) (workload.Status, error) {
	return workload.Status{}, workload.ErrNotFound
}

func (m *machineWorkloads) Reservation(context.Context) (workload.Reservation, error) {
	return workload.Reservation{}, nil
}

func (m *machineWorkloads) Instances(_ context.Context, _, owner string) ([]string, error) {
	return m.running[owner], nil
}

func TestARevokedMachineRemovesItsWorkloadsAndFails(t *testing.T) {
	b := &machineWorkloads{running: map[string][]string{"dp-1": {"i-1", "i-2"}, "dp-2": {"not-mine"}}}
	err := stopRevoked(domain.ErrKeyRefused, b, "dp-1", slog.New(slog.DiscardHandler))
	if !errors.Is(err, domain.ErrKeyRefused) || !slices.Equal(b.deleted, []string{"i-1", "i-2"}) {
		t.Fatalf("err %v deleted %v", err, b.deleted)
	}
}
