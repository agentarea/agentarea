package service

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/domain"
	projectsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/projects/api"
)

type linkStore struct {
	*fakeStore
	links []domain.FolderLink
}

func (s *linkStore) AdmittingFolderLink(_ context.Context, sess db.Session, project uuid.UUID) (domain.FolderLink, bool, error) {
	for _, l := range s.links {
		if l.WorkspaceID == sess.Workspace().ID() && l.ProjectID == project.String() && l.RevokedAt == nil {
			return l, true, nil
		}
	}
	return domain.FolderLink{}, false, nil
}

func (s *linkStore) FolderLinkByToken(_ context.Context, _ db.Querier, token string) (domain.FolderLink, bool, error) {
	for _, l := range s.links {
		if l.Token == token {
			return l, true, nil
		}
	}
	return domain.FolderLink{}, false, nil
}

func (s *linkStore) InsertFolderLink(_ context.Context, sess db.Session, l domain.FolderLink, now time.Time) (domain.FolderLink, error) {
	l.ID, l.WorkspaceID, l.CreatedAt = uuid.NewString(), sess.Workspace().ID(), now
	s.links = append(s.links, l)
	return l, nil
}

func (s *linkStore) UpdateFolderLink(_ context.Context, _ db.Session, l domain.FolderLink) (domain.FolderLink, bool, error) {
	for i := range s.links {
		if s.links[i].ID == l.ID && s.links[i].RevokedAt == nil {
			s.links[i] = l
			return l, true, nil
		}
	}
	return domain.FolderLink{}, false, nil
}

func (s *linkStore) RevokeFolderLink(_ context.Context, sess db.Session, project uuid.UUID, now time.Time) (bool, error) {
	for i := range s.links {
		if l := s.links[i]; l.WorkspaceID == sess.Workspace().ID() && l.ProjectID == project.String() && l.RevokedAt == nil {
			s.links[i].RevokedAt = &now
			return true, nil
		}
	}
	return false, nil
}

// linkGraph answers each check from can, keyed "subject relation object id".
type linkGraph struct {
	*graph
	can map[string]bool
}

func (g linkGraph) Check(_ context.Context, subject, relation, _, id string) (bool, error) {
	return g.can[subject+" "+relation+" "+id], nil
}

func (g linkGraph) BatchCheck(ctx context.Context, items []authz.CheckItem) ([]bool, error) {
	return checkEach(ctx, g, items)
}

type oneFolder struct{ id, name string }

func (f oneFolder) Named(_ context.Context, _ scope.Workspace, ids []string) (map[string]projectsapi.Folder, error) {
	if slices.Contains(ids, f.id) {
		return map[string]projectsapi.Folder{f.id: {ID: f.id, Name: f.name}}, nil
	}
	return map[string]projectsapi.Folder{}, nil
}

func (oneFolder) Ancestors(context.Context, scope.Workspace, string) ([]projectsapi.Folder, error) {
	return nil, nil
}

type linkWorld struct {
	svc    *Service
	st     *linkStore
	g      *graph
	can    map[string]bool
	ws     scope.Workspace
	folder string
	owner  authn.Caller
}

func newLinkWorld(t *testing.T) linkWorld {
	t.Helper()
	svc, st, g := setup("")
	ls := &linkStore{fakeStore: st}
	wsID, folder := uuid.NewString(), uuid.NewString()
	ws, err := scope.NewWorkspace(wsID, "acme")
	if err != nil {
		t.Fatal(err)
	}
	st.workspaces[wsID] = domain.Workspace{ID: wsID, Slug: "acme", Name: "Acme"}
	can := map[string]bool{authz.UserSubject("owner") + " " + authz.CanManage + " " + folder: true}
	svc.d.Store, svc.d.Reader, svc.d.Folders = ls, linkGraph{graph: g, can: can}, oneFolder{id: folder, name: "Client"}
	svc.d.APIURL = "https://api.example.test/"
	owner := authn.Caller{Principal: authn.Principal{UserID: "owner", Credential: &authn.Credential{Kind: authn.KindSession}}, Workspace: ws}
	return linkWorld{svc: svc, st: ls, g: g, can: can, ws: ws, folder: folder, owner: owner}
}

func session(user, email string) authn.Principal {
	return authn.Principal{UserID: user, Email: email, Credential: &authn.Credential{Kind: authn.KindSession}}
}

func TestAFolderManagerTurnsTheLinkOnChangesItResetsItAndTurnsItOff(t *testing.T) {
	w := newLinkWorld(t)
	ctx := context.Background()
	if _, err := w.svc.SetFolderLink(ctx, w.owner, w.folder, FolderLinkSettings{Role: domain.RoleManager}, false); !errors.Is(err, domain.ErrFolderLinkRole) {
		t.Fatalf("a manager link: %v", err)
	}
	guest := authn.Caller{Principal: session("guest", ""), Workspace: w.ws}
	w.can[authz.UserSubject("guest")+" "+authz.CanRead+" "+w.folder] = true
	if _, err := w.svc.SetFolderLink(ctx, guest, w.folder, FolderLinkSettings{Role: domain.RoleViewer}, false); !errors.Is(err, domain.ErrCannotShare) {
		t.Fatalf("a reader set the link: %v", err)
	}
	on, err := w.svc.SetFolderLink(ctx, w.owner, w.folder, FolderLinkSettings{Role: domain.RoleViewer, AppRole: authz.AppsViewer, EmailDomain: ptr(" @Client.CO ")}, false)
	if err != nil {
		t.Fatal(err)
	}
	if on.MCPURL != "https://api.example.test/mcp/s/"+on.Link.Token || *on.Link.EmailDomain != "client.co" || on.FolderName != "Client" {
		t.Fatalf("link %+v", on)
	}
	changed, err := w.svc.SetFolderLink(ctx, w.owner, w.folder, FolderLinkSettings{Role: domain.RoleEditor}, false)
	if err != nil || changed.Link.Token != on.Link.Token || changed.Link.Role != domain.RoleEditor || changed.Link.AppRole != "" || changed.Link.EmailDomain != nil {
		t.Fatalf("changed %+v %v", changed, err)
	}
	reset, err := w.svc.SetFolderLink(ctx, w.owner, w.folder, FolderLinkSettings{Role: domain.RoleEditor}, true)
	if err != nil || reset.Link.Token == on.Link.Token {
		t.Fatalf("reset %+v %v", reset, err)
	}
	if _, err := w.svc.PreviewFolderLink(ctx, on.Link.Token); !errors.Is(err, domain.ErrFolderLinkNotFound) {
		t.Fatalf("the old address still admits: %v", err)
	}
	if ws, err := (FolderLinks{S: w.svc}).LinkWorkspace(ctx, on.Link.Token); err != nil || ws != w.ws.ID() {
		t.Fatalf("an agent connected by the old address lost its workspace: %q %v", ws, err)
	}
	if err := w.svc.RevokeFolderLink(ctx, w.owner, w.folder); err != nil {
		t.Fatal(err)
	}
	if got, err := w.svc.FolderLink(ctx, w.owner, w.folder); err != nil || got != nil {
		t.Fatalf("after turning off %+v %v", got, err)
	}
	if _, err := (FolderLinks{S: w.svc}).LinkWorkspace(ctx, "unknown-token-0000"); !errors.Is(err, api.ErrFolderLinkNotFound) {
		t.Fatalf("unknown token %v", err)
	}
}

func TestJoiningALinkGivesItsRolesOnTheFolderAndKeepsWhatSomeoneHas(t *testing.T) {
	w := newLinkWorld(t)
	ctx := context.Background()
	on, err := w.svc.SetFolderLink(ctx, w.owner, w.folder, FolderLinkSettings{Role: domain.RoleViewer, AppRole: authz.AppsViewer}, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.JoinFolderLink(ctx, authn.Principal{UserID: "bot", Credential: &authn.Credential{Kind: authn.KindAPIKey}}, on.Link.Token); !errors.Is(err, domain.ErrFolderLinkSession) {
		t.Fatalf("an API key joined: %v", err)
	}
	joined, err := w.svc.JoinFolderLink(ctx, session("client", "c@client.co"), on.Link.Token)
	if err != nil {
		t.Fatal(err)
	}
	if joined.WorkspaceSlug != "acme" || joined.FolderName != "Client" {
		t.Fatalf("joined %+v", joined)
	}
	if !w.st.members[w.ws.ID()+"/client"] {
		t.Fatal("the client got no membership")
	}
	held, err := authz.FolderRoles(ctx, w.g, w.folder)
	if err != nil {
		t.Fatal(err)
	}
	if g := held[authz.UserSubject("client")]; g.Folder != domain.RoleViewer || g.Apps != authz.AppsViewer {
		t.Fatalf("client holds %+v", g)
	}
	if !slices.Contains(w.g.writes, authz.WorkspaceMembership(w.ws.ID(), "client")) {
		t.Fatalf("not a workspace member in the graph: %v", w.g.writes)
	}

	before := len(w.g.writes)
	w.can[authz.UserSubject("editor")+" "+authz.CanRead+" "+w.folder] = true
	if _, err := w.svc.JoinFolderLink(ctx, session("editor", "e@acme.co"), on.Link.Token); err != nil {
		t.Fatal(err)
	}
	if len(w.g.writes) != before {
		t.Fatalf("someone who opens the folder had their roles changed: %v", w.g.writes[before:])
	}
}

func TestALinkLimitedToADomainAdmitsOnlyAVerifiedAddressThere(t *testing.T) {
	w := newLinkWorld(t)
	ctx := context.Background()
	on, err := w.svc.SetFolderLink(ctx, w.owner, w.folder, FolderLinkSettings{Role: domain.RoleViewer, EmailDomain: ptr("client.co")}, false)
	if err != nil {
		t.Fatal(err)
	}
	w.svc.d.Directory = directory{
		"stranger": {UserID: "stranger", Email: ptr("x@client.co")},
		"spoof":    {UserID: "spoof", VerifiedEmails: []string{"x@notclient.co"}},
		"client":   {UserID: "client", VerifiedEmails: []string{"Ann@Client.co"}},
	}
	for _, user := range []string{"stranger", "spoof"} {
		if _, err := w.svc.JoinFolderLink(ctx, session(user, "x@client.co"), on.Link.Token); !errors.Is(err, domain.ErrFolderLinkDomain) {
			t.Fatalf("%s joined: %v", user, err)
		}
	}
	if _, err := w.svc.JoinFolderLink(ctx, session("client", "ann@client.co"), on.Link.Token); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(on.MCPURL, "https://api.example.test/mcp/s/") {
		t.Fatal(on.MCPURL)
	}
}
