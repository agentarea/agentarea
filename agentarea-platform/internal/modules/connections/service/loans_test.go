package service

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/store"
)

type namedStore map[string][]store.NamedInstance

func (n namedStore) ConnectionsNamed(_ context.Context, _ db.Session, name string) ([]store.NamedInstance, error) {
	return n[name], nil
}

func (n namedStore) CreatedBy(_ context.Context, _ db.Session, userID string, _ time.Time) ([]string, error) {
	var out []string
	for _, rows := range n {
		for _, r := range rows {
			if r.CreatedBy == userID {
				out = append(out, r.ID.String())
			}
		}
	}
	return out, nil
}

func (n namedStore) ConnectionRefs(_ context.Context, _ db.Session, ids []uuid.UUID) (map[uuid.UUID]store.ConnectionRef, error) {
	out := map[uuid.UUID]store.ConnectionRef{}
	for name, rows := range n {
		for _, r := range rows {
			if slices.Contains(ids, r.ID) {
				out[r.ID] = store.ConnectionRef{Name: name}
			}
		}
	}
	return out, nil
}

type tupleLog struct{ writes, deletes, held []authz.Tuple }

func (t *tupleLog) Write(_ context.Context, w, d []authz.Tuple) error {
	t.writes, t.deletes = append(t.writes, w...), append(t.deletes, d...)
	t.held = append(t.held, w...)
	for _, del := range d {
		t.held = slices.DeleteFunc(t.held, func(h authz.Tuple) bool { return h == del })
	}
	return nil
}

func (t *tupleLog) Read(_ context.Context, q authz.Query) ([]authz.Tuple, error) {
	var out []authz.Tuple
	for _, h := range t.held {
		if (q.ID == "" || h.Object == authz.ObjectRef(q.Type, q.ID)) && (q.Relation == "" || h.Relation == q.Relation) &&
			(q.User == "" || h.User == q.User) {
			out = append(out, h)
		}
	}
	return out, nil
}

func TestWithdrawAllOfTakesBackOnlyTheMembersPersonalLoans(t *testing.T) {
	ws, _ := scope.NewWorkspace(uuid.NewString(), "w")
	personal, shared, theirs := uuid.New(), uuid.New(), uuid.New()
	g := &tupleLog{}
	for _, id := range []uuid.UUID{personal, theirs} {
		g.held = append(g.held, authz.Tuple{User: authz.EveryUser, Relation: authz.RelPersonal, Object: authz.ObjectRef(authz.TypeResource, id.String())})
	}
	l := Loans{DB: memDB{}, Graph: g, Store: namedStore{
		"p": {{ID: personal, CreatedBy: "alice"}}, "s": {{ID: shared, CreatedBy: "alice"}}, "t": {{ID: theirs, CreatedBy: "bob"}},
	}}
	ctx := context.Background()
	for _, id := range []uuid.UUID{personal, shared, theirs} {
		if err := l.Lend(ctx, id.String(), "a1"); err != nil {
			t.Fatal(err)
		}
	}
	if err := l.Lend(ctx, personal.String(), "a2"); err != nil {
		t.Fatal(err)
	}
	if n, err := l.LentConnections(ctx, ws, "alice"); err != nil || n != 1 {
		t.Fatalf("lent connections = %d %v, want the one personal connection", n, err)
	}
	sess := db.NewSession(ws, nil)
	if n, err := l.WithdrawAllOf(ctx, sess, "alice", time.Now()); err != nil || n != 2 {
		t.Fatalf("withdrew %d %v, want both loans of the personal connection", n, err)
	}
	for _, id := range []uuid.UUID{shared, theirs} {
		if got, _ := g.Read(ctx, authz.Query{Type: authz.TypeResource, ID: id.String(), Relation: authz.RelConnectionUser}); len(got) != 1 {
			t.Errorf("loan on %s = %v, want it kept", id, got)
		}
	}
	deletes := len(g.deletes)
	if n, err := l.WithdrawAllOf(ctx, sess, "alice", time.Now()); err != nil || n != 0 || len(g.deletes) != deletes {
		t.Fatalf("second withdraw = %d %v, %d more deletes; want nothing", n, err, len(g.deletes)-deletes)
	}
}

func TestBindName(t *testing.T) {
	ws, _ := scope.NewWorkspace(uuid.NewString(), "w")
	c := authn.Caller{Principal: authn.Principal{UserID: "me"}, Workspace: ws}
	platform := "platform"
	mine, theirs, plat, dup := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	l := Loans{DB: memDB{}, Store: namedStore{
		"mine":   {{ID: mine, CreatedBy: "me"}},
		"theirs": {{ID: theirs, CreatedBy: "you"}},
		"plat":   {{ID: plat, CreatedBy: "ops", ManagedBy: &platform}},
		"dup":    {{ID: dup, CreatedBy: "me"}, {ID: uuid.New(), CreatedBy: "me"}},
	}}
	for name, want := range map[string]string{"mine": mine.String(), "plat": plat.String(), "none": ""} {
		if got, err := l.BindName(context.Background(), c, name, true); err != nil || got != want {
			t.Errorf("%s: %q %v", name, got, err)
		}
	}
	for name, detail := range map[string]string{
		"theirs": "the connection named 'theirs' was added by someone else; name the one to use by its id.",
		"dup":    "2 connections here are named 'dup'; name the one to use by its id.",
	} {
		var ne *api.MCPNameError
		if _, err := l.BindName(context.Background(), c, name, true); !errors.As(err, &ne) || ne.Detail != detail {
			t.Errorf("%s: %v", name, err)
		}
		if got, err := l.BindName(context.Background(), c, name, false); err != nil || got != "" {
			t.Errorf("%s kept: %q %v", name, got, err)
		}
	}
}

func TestLendAndWithdrawWriteTheLoan(t *testing.T) {
	g := &tupleLog{}
	l := Loans{Graph: g}
	if err := l.Lend(context.Background(), "c1", "a1"); err != nil {
		t.Fatal(err)
	}
	if err := l.Withdraw(context.Background(), "c1", "a1"); err != nil {
		t.Fatal(err)
	}
	want := authz.Tuple{User: "Agent:a1", Relation: "connection_user", Object: "resource:c1"}
	if len(g.writes) != 1 || g.writes[0] != want || len(g.deletes) != 1 || g.deletes[0] != want {
		t.Fatalf("writes %+v deletes %+v", g.writes, g.deletes)
	}
}

func TestWithdrawFromTakesBackWhatThisWorkspaceLentThePerson(t *testing.T) {
	ws, _ := scope.NewWorkspace(uuid.NewString(), "w")
	here, elsewhere := uuid.New(), uuid.New()
	kept := []authz.Tuple{authz.PersonLoan(elsewhere.String(), "bob"), authz.PersonLoan(here.String(), "carol"), authz.ConnectionLoan(here.String(), "a1")}
	g := &tupleLog{held: append(slices.Clone(kept), authz.PersonLoan(here.String(), "bob"))}
	l := Loans{DB: memDB{}, Graph: g, Store: namedStore{"p": {{ID: here, CreatedBy: "alice"}}}}
	if n, err := l.WithdrawFrom(context.Background(), db.NewSession(ws, nil), "bob"); err != nil || n != 1 {
		t.Fatalf("withdrew %d %v, want one", n, err)
	}
	if !slices.Equal(g.held, kept) {
		t.Fatalf("held = %v, want %v", g.held, kept)
	}
}
