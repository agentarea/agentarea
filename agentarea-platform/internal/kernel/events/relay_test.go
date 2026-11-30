package events

import (
	"context"
	"errors"
	"slices"
	"testing"
)

// A handler's savepoint is released after it fails as after it succeeds, so none pile up in a batch.
func TestEveryHandlerSavepointIsReleased(t *testing.T) {
	var ran []string
	exec := func(_ context.Context, sql string) error {
		ran = append(ran, sql)
		return nil
	}
	if herr, err := saved(context.Background(), exec, func() error { return errors.New("down") }); herr == nil || err != nil {
		t.Fatalf("failing handler: %v %v", herr, err)
	}
	if herr, err := saved(context.Background(), exec, func() error { return nil }); herr != nil || err != nil {
		t.Fatalf("handler: %v %v", herr, err)
	}
	want := []string{"SAVEPOINT outbox_handler", "ROLLBACK TO SAVEPOINT outbox_handler", "RELEASE SAVEPOINT outbox_handler",
		"SAVEPOINT outbox_handler", "RELEASE SAVEPOINT outbox_handler"}
	if !slices.Equal(ran, want) {
		t.Fatalf("ran %q", ran)
	}
}
