package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/url"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/store"
	"github.com/agentarea/agentarea/agentarea-platform/internal/schema"
)

func testPools(t *testing.T) *db.Pools {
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
	if err := sqlDB.Close(); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}
	password, _ := u.User.Password()
	p, err := db.Open(context.Background(), db.Config{
		Host: u.Hostname(), Port: port, Name: u.Path[1:], User: u.User.Username(), Password: password,
		SSLMode: u.Query().Get("sslmode"), PoolSize: 20, PoolTimeout: 5 * time.Second,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

// dbService is the service over the test database, with a workspace whose admin is admin.
func dbService(t *testing.T, p *db.Pools, maxMachines int) (*Service, string) {
	t.Helper()
	ws := uuid.NewString()
	g := newGraph()
	g.admins[admin] = ws
	svc := New(Deps{DB: p, Store: store.Store{}, Graph: g, Blocks: blocks{}, Links: &fakeLinks{up: map[string]bool{}}, MaxMachines: maxMachines,
		Reconnect: reconnect, CapacityFresh: capacityFresh, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	return svc, ws
}

func dbToken(t *testing.T, svc *Service, ws string) string {
	t.Helper()
	_, secret, err := svc.CreateJoinToken(context.Background(), caller(t, admin, ws), domain.NewJoinToken{Name: "fleet"})
	if err != nil {
		t.Fatal(err)
	}
	return secret
}

// Joins with two tokens at once never take a workspace past its cap.
func TestConcurrentJoinsStayWithinTheCap(t *testing.T) {
	const cap = 3
	p := testPools(t)
	for range 10 {
		svc, ws := dbService(t, p, cap)
		tokens := []string{dbToken(t, svc, ws), dbToken(t, svc, ws)}
		var wg sync.WaitGroup
		errs := make(chan error, 16)
		for i := range 16 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, err := svc.Join(context.Background(), domain.JoinRequest{Token: tokens[i%2], Name: "box"})
				errs <- err
			}()
		}
		wg.Wait()
		close(errs)
		joined := 0
		for err := range errs {
			switch {
			case err == nil:
				joined++
			case !errors.Is(err, domain.ErrMachineLimit):
				t.Fatal(err)
			}
		}
		machines, err := svc.ListDataplanes(context.Background(), caller(t, admin, ws))
		if err != nil {
			t.Fatal(err)
		}
		if joined != cap || len(machines) != cap {
			t.Fatalf("joined %d, %d machines, cap %d", joined, len(machines), cap)
		}
	}
}

// A machine long unseen, or joined and never connected, holds no place under
// the cap: a machine without its state volume joins again on every start.
func TestOnlyMachinesSeenLatelyCountTowardTheCap(t *testing.T) {
	p := testPools(t)
	svc, ws := dbService(t, p, 2)
	token := dbToken(t, svc, ws)
	ctx := context.Background()
	stale, err := svc.Join(ctx, domain.JoinRequest{Token: token, Name: "stale"})
	if err != nil {
		t.Fatal(err)
	}
	orphan, err := svc.Join(ctx, domain.JoinRequest{Token: token, Name: "orphan"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Join(ctx, domain.JoinRequest{Token: token, Name: "third"}); !errors.Is(err, domain.ErrMachineLimit) {
		t.Fatalf("past the cap: %v", err)
	}
	if err := p.Global().Write(ctx, func(ctx context.Context, q db.Querier) error {
		if _, err := q.Exec(ctx, `UPDATE dataplanes SET last_seen_at = now() - interval '31 days' WHERE id = $1`, stale.ID); err != nil {
			return err
		}
		_, err := q.Exec(ctx, `UPDATE dataplanes SET created_at = now() - interval '25 hours' WHERE id = $1`, orphan.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"third", "fourth"} {
		if _, err := svc.Join(ctx, domain.JoinRequest{Token: token, Name: name}); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if _, err := svc.Join(ctx, domain.JoinRequest{Token: token, Name: "fifth"}); !errors.Is(err, domain.ErrMachineLimit) {
		t.Fatalf("past the cap again: %v", err)
	}
}

// What is left connected after a person is blocked: their live machines, nobody else's.
func TestMachinesJoinedByNamesTheTokensMaker(t *testing.T) {
	p := testPools(t)
	svc, ws := dbService(t, p, 3)
	ctx := context.Background()
	maker := "maker-" + ws
	token := dbToken(t, svc, ws)
	j, err := svc.Join(ctx, domain.JoinRequest{Token: token, Name: "box"})
	if err != nil {
		t.Fatal(err)
	}
	of := func(userID string) (ids []string) {
		t.Helper()
		err := p.Global().Write(ctx, func(ctx context.Context, q db.Querier) error {
			machines, err := store.Store{}.MachinesJoinedBy(ctx, q, userID)
			for _, m := range machines {
				if m.WorkspaceID == ws {
					ids = append(ids, m.ID)
				}
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return ids
	}
	if got := of(admin); len(got) != 1 || got[0] != j.ID {
		t.Fatalf("machines %v, want %s", got, j.ID)
	}
	if got := of(maker); len(got) != 0 {
		t.Fatalf("somebody else's machines: %v", got)
	}
}
