package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/domain"
)

func TestSigningInAcceptsTheInvitationsSentToAVerifiedAddress(t *testing.T) {
	ws := uuid.NewString()
	invite := func(st *fakeStore, email string, expires time.Time) string {
		id := uuid.NewString()
		st.invitations[id] = domain.Invitation{ID: id, WorkspaceID: ws, Email: &email, Status: domain.StatusPending, ExpiresAt: expires}
		return id
	}
	session := func(user string) authn.Principal {
		return authn.Principal{UserID: user, Email: "jane@x.co", Credential: &authn.Credential{Kind: authn.KindSession}, AdminWorkspaces: []string{}}
	}
	for name, c := range map[string]struct {
		verified []string
		email    string
		expires  time.Time
		p        func(string) authn.Principal
		accepted bool
	}{
		"verified":            {[]string{"Jane@X.co"}, "jane@x.co", now().Add(time.Hour), session, true},
		"not verified":        {nil, "jane@x.co", now().Add(time.Hour), session, false},
		"another verified":    {[]string{"jane@y.co"}, "jane@x.co", now().Add(time.Hour), session, false},
		"expired":             {[]string{"jane@x.co"}, "jane@x.co", now().Add(-time.Hour), session, false},
		"addressed elsewhere": {[]string{"jane@x.co"}, "bob@x.co", now().Add(time.Hour), session, false},
		"api key": {[]string{"jane@x.co"}, "jane@x.co", now().Add(time.Hour), func(user string) authn.Principal {
			p := session(user)
			p.Credential = &authn.Credential{Kind: authn.KindAPIKey}
			return p
		}, false},
	} {
		svc, st, _ := setup("")
		user := uuid.NewString()
		svc.d.Directory = directory{user: {UserID: user, Email: ptr("jane@x.co"), VerifiedEmails: c.verified}}
		id := invite(st, c.email, c.expires)
		if _, err := svc.ListWorkspaces(context.Background(), c.p(user)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		inv := st.invitations[id]
		accepted := inv.Status == domain.StatusAccepted && inv.AcceptedByUserID != nil && *inv.AcceptedByUserID == user && st.members[ws+"/"+user]
		if accepted != c.accepted {
			t.Errorf("%s: accepted %v, invitation %+v", name, accepted, inv)
		}
	}
}
