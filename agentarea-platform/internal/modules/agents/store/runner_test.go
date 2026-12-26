package store

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestRecordRunnerHelloKeepsAChosenDefault(t *testing.T) {
	ctx := context.Background()
	_, s, other := session(t)
	var c Clients
	id := uuid.New()
	if err := c.Insert(ctx, s, id, "u", "Laptop", nil, "codex", time.Now()); err != nil {
		t.Fatal(err)
	}
	first, second := "gpt-5", "gpt-5.5"
	if ok, err := c.RecordRunnerHello(ctx, other, id, true, []byte(`[]`), &first, time.Now()); err != nil || ok {
		t.Fatalf("another workspace wrote the hello: %v %v", ok, err)
	}
	models := []byte(`[{"name":"gpt-5","reasoning_levels":["low"],"default_reasoning":null}]`)
	if ok, err := c.RecordRunnerHello(ctx, s, id, true, models, &first, time.Now()); err != nil || !ok {
		t.Fatalf("hello: %v %v", ok, err)
	}
	if ok, err := c.RecordRunnerHello(ctx, s, id, false, nil, &second, time.Now()); err != nil || !ok {
		t.Fatalf("second hello: %v %v", ok, err)
	}
	row, ok, err := c.Get(ctx, s, id)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	if row.DefaultModel == nil || *row.DefaultModel != first {
		t.Fatalf("default model: %v", row.DefaultModel)
	}
	if string(row.Models) == "" || string(row.Models) == "null" {
		t.Fatalf("models were dropped by a hello without them: %s", row.Models)
	}
}

func TestAClientKeepsTheLatestReadingOfItsPlanUntilItsLoginChanges(t *testing.T) {
	ctx := context.Background()
	_, s, other := session(t)
	var c Clients
	id := uuid.New()
	if err := c.Insert(ctx, s, id, "u", "Laptop", nil, "claude", time.Now()); err != nil {
		t.Fatal(err)
	}
	machine, next := uuid.New(), uuid.New()
	for _, m := range []uuid.UUID{machine, next} {
		if _, err := s.Q().Exec(ctx, `INSERT INTO dataplanes (id, workspace_id, name, key_hash, key_prefix, created_at) VALUES ($1, $2, 'm', $3, 'p', now())`,
			m, s.Workspace().ID(), m.String()); err != nil {
			t.Fatal(err)
		}
	}
	bind := func(m uuid.UUID) {
		t.Helper()
		if ok, err := c.SetDataplane(ctx, s, id, &m, "user:u", time.Now()); err != nil || !ok {
			t.Fatal(ok, err)
		}
	}
	bind(machine)
	stored := func() string {
		t.Helper()
		row, ok, err := c.Get(ctx, s, id)
		if err != nil || !ok {
			t.Fatal(ok, err)
		}
		return string(row.PlanUsage)
	}
	reading := func(at int64) []byte { return fmt.Appendf(nil, `{"read_at": %d, "windows": []}`, at) }
	for _, at := range []int64{200, 100} {
		if err := c.RecordPlanUsage(ctx, s, id, machine, "claude", reading(at), at); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.RecordPlanUsage(ctx, other, id, machine, "claude", reading(300), 300); err != nil {
		t.Fatal(err)
	}
	if got := stored(); got != string(reading(200)) {
		t.Fatalf("an earlier reading or another workspace's replaced it: %s", got)
	}
	row, _, err := c.Get(ctx, s, id)
	if err != nil {
		t.Fatal(err)
	}
	row.Kind = "codex"
	if err := c.Update(ctx, s, row, time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := stored(); got != "" {
		t.Fatalf("the plan of another CLI stayed: %s", got)
	}
	bind(next)
	for _, late := range []struct {
		machine uuid.UUID
		kind    string
	}{{machine, "codex"}, {next, "claude"}} {
		if err := c.RecordPlanUsage(ctx, s, id, late.machine, late.kind, reading(400), 400); err != nil {
			t.Fatal(err)
		}
		if got := stored(); got != "" {
			t.Fatalf("a turn that outlived the change of machine or CLI wrote its plan: %s", got)
		}
	}
	if err := c.RecordPlanUsage(ctx, s, id, next, "codex", reading(400), 400); err != nil {
		t.Fatal(err)
	}
	if got := stored(); got != string(reading(400)) {
		t.Fatalf("the plan on the new machine: %s", got)
	}
}
