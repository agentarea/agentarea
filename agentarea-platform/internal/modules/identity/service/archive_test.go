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
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/domain"
)

func (f *fakeStore) WorkspaceByRef(_ context.Context, _ db.Querier, ref string) (domain.Workspace, bool, error) {
	for _, w := range f.workspaces {
		if w.ID == ref || w.Slug == ref {
			return w, true, nil
		}
	}
	return domain.Workspace{}, false, nil
}

func (f *fakeStore) SetArchived(_ context.Context, s db.Session, at *time.Time, _ string, _ time.Time) (domain.Workspace, bool, error) {
	w := f.workspaces[s.Workspace().ID()]
	changed := (w.ArchivedAt == nil) != (at == nil)
	if changed {
		w.ArchivedAt = at
		f.workspaces[w.ID] = w
	}
	return w, changed, nil
}

func TestArchivingAWorkspace(t *testing.T) {
	ctx := context.Background()
	svc, st, g := setup("")
	box := &outbox{}
	svc.d.Outbox = box.publish
	user, id := uuid.NewString(), uuid.NewString()
	st.workspaces[id] = domain.Workspace{ID: id, Slug: "acme", Name: "Acme", OwnerUserID: user}
	session := authn.Principal{UserID: user, Email: "jane@x.co", Credential: &authn.Credential{Kind: authn.KindSession}, AdminWorkspaces: []string{id}}

	if _, err := svc.ArchiveWorkspace(ctx, session, "acme"); !errors.Is(err, authz.ErrNotWorkspaceAdmin) {
		t.Fatalf("the graph refused and the owner's row let them in: %v", err)
	}
	g.allowed = true
	key := session
	key.Credential = &authn.Credential{Kind: authn.KindAPIKey}
	if _, err := svc.ArchiveWorkspace(ctx, key, "acme"); err == nil {
		t.Fatal("an API key archived its workspace")
	}
	if _, err := svc.ArchiveWorkspace(ctx, session, "nobody"); !errors.Is(err, authz.ErrNotWorkspaceAdmin) {
		t.Fatalf("a workspace that does not exist: %v", err)
	}

	g.checks = nil
	for range 2 {
		if w, err := svc.ArchiveWorkspace(ctx, session, "acme"); err != nil || w.ArchivedAt == nil {
			t.Fatalf("%+v %v", w, err)
		}
	}
	if want := authz.UserSubject(user) + " workspaces_archive Workspace:" + id; g.checks[0] != want {
		t.Fatalf("asked %v, want %q", g.checks, want)
	}
	if len(box.queued) != 1 || box.queued[0].EventType != api.WorkspaceArchivedEvent {
		t.Fatalf("queued %+v, want one archiving", box.queued)
	}
	if got, err := svc.ListWorkspaces(ctx, session); err != nil || len(got) != 0 {
		t.Fatalf("listed %+v %v", got, err)
	}
	if _, ok := st.workspaces[user]; ok {
		t.Fatal("archiving the last workspace made a personal one")
	}
	if got, err := svc.ArchivedWorkspaces(ctx, session); err != nil || len(got) != 1 || !got[0].CanAdminister {
		t.Fatalf("archived %+v %v", got, err)
	}
	g.allowed = false
	if got, err := svc.ArchivedWorkspaces(ctx, session); err != nil || len(got) != 0 {
		t.Fatalf("someone who may not restore it sees %+v %v", got, err)
	}
	g.allowed = true

	if w, err := svc.RestoreWorkspace(ctx, session, id); err != nil || w.ArchivedAt != nil {
		t.Fatalf("%+v %v", w, err)
	}
	if got, err := svc.ListWorkspaces(ctx, session); err != nil || len(got) != 1 {
		t.Fatalf("restored, listed %+v %v", got, err)
	}
}

func TestAnUnreadableGraphArchivesNothing(t *testing.T) {
	svc, st, g := setup("")
	id := uuid.NewString()
	st.workspaces[id] = domain.Workspace{ID: id, Slug: "acme", OwnerUserID: "u"}
	g.checkFail = &authz.UnavailableError{}
	p := authn.Principal{UserID: "u", Credential: &authn.Credential{Kind: authn.KindSession}}
	if _, err := svc.ArchiveWorkspace(context.Background(), p, "acme"); err == nil || errors.Is(err, authz.ErrNotWorkspaceAdmin) {
		t.Fatalf("an outage read as a refusal: %v", err)
	}
	if st.workspaces[id].ArchivedAt != nil {
		t.Fatal("archived without an answer")
	}
}

func TestAnArchivedWorkspaceTakesNobodyIn(t *testing.T) {
	svc, st, _ := setup("")
	id := uuid.NewString()
	at := now()
	st.workspaces[id] = domain.Workspace{ID: id, Slug: "acme", ArchivedAt: &at}
	inv := domain.Invitation{ID: uuid.NewString(), WorkspaceID: id, Status: domain.StatusPending, ExpiresAt: now().Add(time.Hour)}
	st.invitations[hashToken("tok")] = inv
	p := authn.Principal{UserID: "u", Credential: &authn.Credential{Kind: authn.KindSession}}
	if _, err := svc.AcceptInvitation(context.Background(), p, "tok"); !errors.Is(err, domain.ErrInvitationArchived) {
		t.Fatalf("accepted: %v", err)
	}
	if _, err := svc.PreviewInvitation(context.Background(), p, "tok"); !errors.Is(err, domain.ErrInvitationArchived) {
		t.Fatalf("previewed: %v", err)
	}
	if got := st.invitations[hashToken("tok")]; got.Status != domain.StatusPending || slices.Contains(st.revoked, uuid.MustParse(inv.ID)) {
		t.Fatalf("the invitation was spent: %+v", got)
	}
}
