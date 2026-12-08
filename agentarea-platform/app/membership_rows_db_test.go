package app

import (
	"context"
	"log/slog"
	"slices"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	kevents "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/events"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity"
	identityapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/api"
)

// A member the graph holds with no membership row gets one; the owner, a member with a row and a
// member whose removal still waits for the relay to take them out of the graph get none. A second
// run adds nothing.
func TestGraphMembersWithoutARowGetOne(t *testing.T) {
	r := newRemoval(t)
	ctx := context.Background()
	for _, u := range []string{"carol", "dave"} {
		if err := authz.GrantWorkspaceMembership(ctx, r.graph, r.ws.ID(), u); err != nil {
			t.Fatal(err)
		}
		r.exec(t, `INSERT INTO workspace_invitations (id, created_at, updated_at, workspace_id, token_hash, invited_by, status,
			expires_at, accepted_at, accepted_by_user_id) VALUES (gen_random_uuid(), now(), now(), $1, md5(random()::text), 'owner',
			'accepted', now() + interval '1 day', now(), $2)`, r.ws.ID(), u)
	}
	if err := r.d.Write(ctx, r.ws, func(ctx context.Context, s db.Session) error {
		return kevents.Publish(ctx, s, "owner", kevents.NewEnvelope(identityapi.MembershipEndedEvent,
			identityapi.MembershipEndedData(r.ws.ID(), "dave", identityapi.WorkStop, "owner")))
	}); err != nil {
		t.Fatal(err)
	}
	step := identity.MembershipRows(slog.Default())
	members := func() []string {
		t.Helper()
		if err := r.d.Global().Write(ctx, func(ctx context.Context, q db.Querier) error {
			return step.Apply(ctx, q, func(context.Context) (authz.Graph, error) { return r.graph, nil })
		}); err != nil {
			t.Fatal(err)
		}
		var users []string
		if err := r.d.Global().Write(ctx, func(ctx context.Context, q db.Querier) error {
			rows, err := q.Query(ctx, `SELECT user_id FROM workspace_memberships WHERE workspace_id = $1 ORDER BY user_id`, r.ws.ID())
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var u string
				if err := rows.Scan(&u); err != nil {
					return err
				}
				users = append(users, u)
			}
			return rows.Err()
		}); err != nil {
			t.Fatal(err)
		}
		return users
	}
	if got := members(); !slices.Equal(got, []string{"bob", "carol"}) {
		t.Fatalf("membership rows after the step: %v", got)
	}
	if got := members(); !slices.Equal(got, []string{"bob", "carol"}) {
		t.Fatalf("membership rows after a second run: %v", got)
	}
}

// A member the graph holds without read over the root project, as nothing wrote before members
// could be admitted to selected folders, gets it; a second run writes nothing.
func TestExistingMembersReadTheWorkspaceRoot(t *testing.T) {
	r := newRemoval(t)
	ctx := context.Background()
	if err := authz.GrantWorkspaceMember(ctx, r.graph, r.ws.ID(), "erin"); err != nil {
		t.Fatal(err)
	}
	r.exec(t, `INSERT INTO workspace_invitations (id, created_at, updated_at, workspace_id, token_hash, invited_by, status,
		expires_at, accepted_at, accepted_by_user_id) VALUES (gen_random_uuid(), now(), now(), $1, md5(random()::text), 'owner',
		'accepted', now() + interval '1 day', now(), 'erin')`, r.ws.ID())
	reads := func() bool {
		t.Helper()
		got, err := r.graph.Read(ctx, authz.Query{Type: authz.TypeProject, ID: authz.RootProjectID(r.ws.ID()), Relation: authz.RelReader, User: authz.UserSubject("erin")})
		if err != nil {
			t.Fatal(err)
		}
		return len(got) == 1
	}
	if reads() {
		t.Fatal("erin reads the root before the step")
	}
	step := identity.MemberRootAccess(slog.Default())
	for range 2 {
		if err := r.d.Global().Write(ctx, func(ctx context.Context, q db.Querier) error {
			return step.Apply(ctx, q, func(context.Context) (authz.Graph, error) { return r.graph, nil })
		}); err != nil {
			t.Fatal(err)
		}
		if !reads() {
			t.Fatal("erin does not read the root after the step")
		}
	}
}
