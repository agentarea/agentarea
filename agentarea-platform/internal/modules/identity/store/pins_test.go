package store

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/domain"
)

func TestPinsAreEachPersonsOwnAndKeepTheirOrder(t *testing.T) {
	ctx := context.Background()
	pool := openPool(t)
	var st Store
	s := newWorkspace(t, pool, "owner-"+uuid.NewString())
	board := domain.Pin{Kind: domain.PinApp, Ref: uuid.NewString() + "/board"}
	chart := domain.Pin{Kind: domain.PinApp, Ref: uuid.NewString() + "/chart"}
	now := time.Now()

	if err := st.ReplacePins(ctx, s, "me", []domain.Pin{chart, board}, now); err != nil {
		t.Fatal(err)
	}
	if err := st.ReplacePins(ctx, s, "someone", []domain.Pin{board}, now); err != nil {
		t.Fatal(err)
	}
	mine, err := st.Pins(ctx, s, "me")
	if err != nil {
		t.Fatal(err)
	}
	if len(mine) != 2 || mine[0] != chart || mine[1] != board {
		t.Fatalf("my pins in my order: %v", mine)
	}

	if err := st.ReplacePins(ctx, s, "me", []domain.Pin{board}, now); err != nil {
		t.Fatal(err)
	}
	mine, _ = st.Pins(ctx, s, "me")
	theirs, _ := st.Pins(ctx, s, "someone")
	if len(mine) != 1 || mine[0] != board || len(theirs) != 1 {
		t.Fatalf("replacing mine leaves theirs: mine %v theirs %v", mine, theirs)
	}

	other := newWorkspace(t, pool, "owner-"+uuid.NewString())
	if elsewhere, _ := st.Pins(ctx, other, "me"); len(elsewhere) != 0 {
		t.Fatalf("pins are per workspace: %v", elsewhere)
	}
}
