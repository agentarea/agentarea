package store

import (
	"context"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/schema"
)

func openPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("AGENTAREA_DB_TEST_URL")
	if dsn == "" {
		t.Skip("AGENTAREA_DB_TEST_URL is not set")
	}
	sqlDB, err := schema.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if err := schema.Migrate(context.Background(), sqlDB, schema.Core()); err != nil {
		t.Fatal(err)
	}
	_ = sqlDB.Close()
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func newWorkspace(t *testing.T, pool *pgxpool.Pool, owner string) db.Session {
	t.Helper()
	var st Store
	id := uuid.NewString()
	w, err := st.InsertWorkspace(context.Background(), pool, domain.Workspace{ID: id, Slug: "ws-" + id[:8], Name: "W", OwnerUserID: owner})
	if err != nil {
		t.Fatal(err)
	}
	ws, err := scope.NewWorkspace(w.ID, w.Slug)
	if err != nil {
		t.Fatal(err)
	}
	return db.NewSession(ws, pool)
}

func TestWorkspaceSlugAndOwnership(t *testing.T) {
	ctx := context.Background()
	pool := openPool(t)
	var st Store
	owner := "owner-" + uuid.NewString()
	s := newWorkspace(t, pool, owner)
	taken, err := st.SlugTaken(ctx, pool, s.Workspace().Slug())
	if err != nil || !taken {
		t.Fatalf("slug taken = %v %v", taken, err)
	}
	if taken, _ := st.SlugTaken(ctx, pool, "free-"+uuid.NewString()[:8]); taken {
		t.Fatal("a free slug reads as taken")
	}
	_, err = st.InsertWorkspace(ctx, pool, domain.Workspace{ID: uuid.NewString(), Slug: s.Workspace().Slug(), Name: "W", OwnerUserID: owner})
	if err == nil {
		t.Fatal("a duplicate slug was inserted")
	}
	ids, err := st.OwnedWorkspaceIDs(ctx, pool, owner)
	if err != nil || len(ids) != 1 || ids[0] != s.Workspace().ID() {
		t.Fatalf("owned %v %v", ids, err)
	}
}

func TestInvitationAcceptAndAdmit(t *testing.T) {
	ctx := context.Background()
	pool := openPool(t)
	var st Store
	s := newWorkspace(t, pool, "owner")
	email := "a@b.co"
	now := time.Date(2026, 11, 12, 1, 0, 0, 0, time.UTC)
	hash := uuid.NewString()[:32] + uuid.NewString()[:32]
	inv, err := st.InsertInvitation(ctx, s, uuid.New(), &email, hash, "owner", now.AddDate(0, 0, 7), now, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if inv.Status != domain.StatusPending || *inv.Email != email || !inv.ExpiresAt.Equal(now.AddDate(0, 0, 7)) || inv.AcceptedAt != nil {
		t.Fatalf("inserted %+v", inv)
	}
	found, ok, err := st.InvitationByTokenHash(ctx, pool, hash)
	if err != nil || !ok || found.ID != inv.ID {
		t.Fatalf("by hash %+v %v %v", found, ok, err)
	}
	if _, ok, _ := st.InvitationByTokenHash(ctx, pool, "nope"); ok {
		t.Fatal("unknown hash found")
	}
	id := uuid.MustParse(inv.ID)
	if granted, err := st.AddForInvitation(ctx, pool, id, s.Workspace().ID(), "member", now, now); err != nil || granted {
		t.Fatalf("a pending invitation admitted: %v %v", granted, err)
	}
	if err := st.MarkAccepted(ctx, pool, id, "member", now, now); err != nil {
		t.Fatal(err)
	}
	if granted, err := st.AddForInvitation(ctx, pool, id, s.Workspace().ID(), "someone-else", now, now); err != nil || granted {
		t.Fatalf("another user admitted: %v %v", granted, err)
	}
	for range 2 {
		if granted, err := st.AddForInvitation(ctx, pool, id, s.Workspace().ID(), "member", now, now); err != nil || !granted {
			t.Fatalf("admit: %v %v", granted, err)
		}
	}
	var rows int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM workspace_memberships WHERE workspace_id = $1 AND user_id = 'member'`, s.Workspace().ID()).Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("memberships %d %v", rows, err)
	}
	if ok, err := st.MembershipExists(ctx, pool, s.Workspace().ID(), "member"); err != nil || !ok {
		t.Fatalf("membership exists %v %v", ok, err)
	}
	found, _, _ = st.InvitationByTokenHash(ctx, pool, hash)
	if found.Status != domain.StatusAccepted || *found.AcceptedByUserID != "member" || found.MembershipGrantedAt == nil {
		t.Fatalf("after admit %+v", found)
	}
}

func TestInsertAPIKey(t *testing.T) {
	ctx := context.Background()
	pool := openPool(t)
	var st Store
	s := newWorkspace(t, pool, "owner")
	now := time.Date(2026, 11, 12, 1, 0, 0, 0, time.UTC)
	k, err := st.InsertAPIKey(ctx, s, NewAPIKey{ID: uuid.New(), CreatedBy: "owner", Name: "ci", TokenHash: "h" + uuid.NewString(), TokenPrefix: "aat_abcdefgh"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if !k.IsActive || k.AccessCount != 0 || k.ExpiresAt != nil || k.LastAccessedAt != nil || k.AgentID != nil || !k.CreatedAt.Equal(now) {
		t.Fatalf("key %+v", k)
	}
}

func TestABlockReachesTheKeysOfEveryWorkspaceAndIsUndone(t *testing.T) {
	pool := openPool(t)
	ctx := context.Background()
	id := uuid.NewString()
	user, other, own, joined := "blocked-"+id, "other-"+id, "own-"+id, "joined-"+id
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO workspaces (id, slug, name, owner_user_id) VALUES ($1, $1, 'own', $2), ($3, $3, 'joined', $4)`, own, user, joined, other)
	exec(`INSERT INTO workspace_memberships (id, created_at, updated_at, workspace_id, user_id) VALUES ($1, now(), now(), $2, $3)`, uuid.NewString(), joined, user)
	for i, k := range []struct{ ws, by string }{{own, user}, {joined, user}, {joined, other}} {
		exec(`INSERT INTO api_keys (id, workspace_id, created_by, name, token_hash, token_prefix, is_active) VALUES ($1, $2, $3, 'k', $4, 'aat_', true)`,
			uuid.NewString(), k.ws, k.by, id+string(rune('a'+i)))
	}
	s := Store{}
	ids, err := s.WorkspaceIDsOf(ctx, pool, user)
	if err != nil || !slices.Equal(ids, []string{joined, own}) {
		t.Fatalf("workspaces %v, %v", ids, err)
	}
	if n, err := s.DeactivateEveryAPIKeyOf(ctx, pool, user, time.Now()); n != 2 || err != nil {
		t.Fatalf("%d keys off, %v", n, err)
	}
	if n, err := s.DeactivateEveryAPIKeyOf(ctx, pool, other, time.Now()); n != 1 || err != nil {
		t.Fatalf("somebody else's key was touched: %d on, %v", n, err)
	}
	for range 2 { // blocking twice is no error
		if err := s.RecordBlock(ctx, pool, user, "why", time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	for _, want := range []bool{true, false} {
		if was, err := s.DropBlock(ctx, pool, user); was != want || err != nil {
			t.Fatalf("drop: %t, %v; want %t", was, err, want)
		}
	}
}
