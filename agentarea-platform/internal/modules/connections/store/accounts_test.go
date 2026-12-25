package store

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
)

func TestAccounts(t *testing.T) {
	ctx := context.Background()
	pool := openPool(t)
	s, other := workspace(t, pool), workspace(t, pool)
	conn := insertConnection(t, pool, s, "video", nil, "[]")
	r, now := Accounts{}, time.Now()
	add := func(endUser string) uuid.UUID {
		t.Helper()
		id, auth := uuid.New(), uuid.New()
		if _, err := (OAuthConnect{}).InsertOwnedAuth(ctx, s, auth, "u1", domain.AuthConfigNew{Name: "a", AuthType: "oauth2", Config: map[string]any{}}, conn, now); err != nil {
			t.Fatal(err)
		}
		if err := r.Insert(ctx, s, AccountNew{ID: id, ConnectionID: conn, AuthConfigID: auth, EndUserID: endUser, Status: domain.AccountPending, Now: now}); err != nil {
			t.Fatal(err)
		}
		return id
	}
	anna, boris := add("anna"), add("boris")
	ids := func(endUser *string, named ...uuid.UUID) int {
		t.Helper()
		rows, err := r.List(ctx, s, conn, endUser, named)
		if err != nil {
			t.Fatal(err)
		}
		return len(rows)
	}
	if ids(nil) != 2 || ids(ptr("anna")) != 1 || ids(ptr("anna"), boris) != 2 || ids(ptr("vera")) != 0 {
		t.Fatalf("lists: all %d, anna %d, anna and one named %d, vera %d", ids(nil), ids(ptr("anna")), ids(ptr("anna"), boris), ids(ptr("vera")))
	}
	if rows, err := r.List(ctx, other, conn, nil, []uuid.UUID{anna}); err != nil || len(rows) != 0 {
		t.Fatalf("another workspace reads %v, %v", rows, err)
	}
	if ok, err := r.SetStatus(ctx, other, anna, domain.AccountActive, now); err != nil || ok {
		t.Fatalf("another workspace activates: %v %v", ok, err)
	}
	if ok, err := r.SetStatus(ctx, s, anna, domain.AccountActive, now); err != nil || !ok {
		t.Fatalf("activate: %v %v", ok, err)
	}
	if err := r.SetLabel(ctx, s, anna, "Anna's channel", now); err != nil {
		t.Fatal(err)
	}
	rows, err := r.List(ctx, s, conn, ptr("anna"), nil)
	if err != nil || rows[0].Status != domain.AccountActive || rows[0].Label == nil || *rows[0].Label != "Anna's channel" {
		t.Fatalf("%+v %v", rows, err)
	}

	if ok, err := r.SetMode(ctx, other, conn, domain.AccountsEndUser, now); err != nil || ok {
		t.Fatalf("another workspace sets the mode: %v %v", ok, err)
	}
	if ok, err := r.SetMode(ctx, s, conn, domain.AccountsEndUser, now); err != nil || !ok {
		t.Fatalf("mode: %v %v", ok, err)
	}
	if c, _, err := (OpenAPI{}).Full(ctx, s, conn); err != nil || c.Accounts != domain.AccountsEndUser {
		t.Fatalf("connection reads %q, %v", c.Accounts, err)
	}

	// A member's sign-in that comes back late does not make the connection theirs.
	if kind, err := (OAuthConnect{}).AttachConnectionAuth(ctx, s, conn, uuid.MustParse(rows[0].AuthConfigID), now); err != nil || kind != "" {
		t.Fatalf("attached: %q %v", kind, err)
	}

	// Deleting an account's auth config takes the account; deleting the connection takes the rest.
	if _, err := (Auth{}).Delete(ctx, s, uuid.MustParse(rows[0].AuthConfigID)); err != nil {
		t.Fatal(err)
	}
	if ids(nil) != 1 {
		t.Fatalf("%d accounts after one's auth config went", ids(nil))
	}
	if ok, err := (OpenAPI{}).Delete(ctx, s, conn); err != nil || !ok {
		t.Fatalf("delete connection: %v %v", ok, err)
	}
	if ids(nil) != 0 {
		t.Fatal("accounts outlived their connection")
	}
}
