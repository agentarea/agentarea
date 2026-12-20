package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	ksecrets "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/secrets"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/domain"
)

func (f *fakeStore) InsertRegistryCredential(_ context.Context, s db.Session, c domain.RegistryCredential) error {
	for _, have := range f.creds {
		if have.WorkspaceID == s.Workspace().ID() && have.Registry == c.Registry {
			return domain.ErrRegistryCredentialExists
		}
	}
	c.WorkspaceID = s.Workspace().ID()
	f.creds = append(f.creds, c)
	return nil
}

func (f *fakeStore) ListRegistryCredentials(_ context.Context, s db.Session) ([]domain.RegistryCredential, error) {
	var out []domain.RegistryCredential
	for _, c := range f.creds {
		if c.WorkspaceID == s.Workspace().ID() {
			out = append(out, c)
		}
	}
	return out, nil
}

func (f *fakeStore) RegistryCredentialFor(_ context.Context, s db.Session, registry string) (domain.RegistryCredential, bool, error) {
	for _, c := range f.creds {
		if c.WorkspaceID == s.Workspace().ID() && c.Registry == registry {
			return c, true, nil
		}
	}
	return domain.RegistryCredential{}, false, nil
}

func (f *fakeStore) DeleteRegistryCredential(_ context.Context, s db.Session, id string) (bool, error) {
	for i, c := range f.creds {
		if c.WorkspaceID == s.Workspace().ID() && c.ID == id {
			f.creds = append(f.creds[:i], f.creds[i+1:]...)
			return true, nil
		}
	}
	return false, nil
}

// fakeSecrets is a workspace secret catalog: values by id, the ids a caller
// may not use, and the references staged per consumer.
type fakeSecrets struct {
	values     map[string]string // workspace/id -> value
	managed    map[string]bool
	refs       map[string][]ksecrets.Reference // consumer type/id -> refs
	unreadable bool
}

func newSecrets() *fakeSecrets {
	return &fakeSecrets{values: map[string]string{}, managed: map[string]bool{}, refs: map[string][]ksecrets.Reference{}}
}

type secretUse struct {
	f  *fakeSecrets
	ws string
}

func (u secretUse) GetForUse(_ context.Context, id string) (ksecrets.Secret, error) {
	if u.f.managed[id] {
		return ksecrets.Secret{}, &ksecrets.ManagedError{Message: "managed"}
	}
	if _, ok := u.f.values[u.ws+"/"+id]; !ok {
		return ksecrets.Secret{}, &ksecrets.NotFoundError{Message: "secret " + id + " not found"}
	}
	return ksecrets.Secret{ID: id, WorkspaceID: u.ws}, nil
}

func (u secretUse) StageReferences(_ context.Context, s db.Session, consumerType, consumerID string, refs []ksecrets.Reference) error {
	if s.Workspace().ID() != u.ws {
		return errors.New("staged in another workspace's session")
	}
	key := consumerType + "/" + consumerID
	if len(refs) == 0 {
		delete(u.f.refs, key)
		return nil
	}
	u.f.refs[key] = refs
	return nil
}

func (f *fakeSecrets) value(_ context.Context, workspaceID, secretID string) (string, error) {
	if f.unreadable {
		return "", errors.New("secret store down")
	}
	v, ok := f.values[workspaceID+"/"+secretID]
	if !ok {
		return "", errors.New("no such secret")
	}
	return v, nil
}

func newRegistryFixture() (*fixture, *fakeSecrets) {
	f := newFixture()
	sec := newSecrets()
	f.svc = New(Deps{DB: fakeDB{reads: &f.reads}, Store: f.store, Graph: f.graph, Links: f.links, Now: func() time.Time { return f.now },
		Log:         slog.New(slog.NewTextHandler(io.Discard, nil)),
		Secrets:     func(ws scope.Workspace, _ ksecrets.Actor) SecretUse { return secretUse{f: sec, ws: ws.ID()} },
		SecretValue: sec.value})
	return f, sec
}

func TestOnlyAManagerHandlesRegistryCredentials(t *testing.T) {
	f, sec := newRegistryFixture()
	sec.values[ws1+"/s-1"] = "tok"
	ctx := context.Background()
	if _, err := f.svc.CreateRegistryCredential(ctx, caller(t, "member-1", ws1), "ghcr.io", "bot", "s-1"); !errors.Is(err, authz.ErrDenied) {
		t.Fatalf("a member registered a credential: %v", err)
	}
	if _, err := f.svc.ListRegistryCredentials(ctx, caller(t, admin, ws2)); !errors.Is(err, authz.ErrDenied) {
		t.Fatalf("an admin of another workspace listed credentials: %v", err)
	}
	if err := f.svc.DeleteRegistryCredential(ctx, caller(t, "member-1", ws1), "x"); !errors.Is(err, authz.ErrDenied) {
		t.Fatalf("a member deleted a credential: %v", err)
	}
	f.graph.down = true
	if _, err := f.svc.CreateRegistryCredential(ctx, caller(t, admin, ws1), "ghcr.io", "bot", "s-1"); err == nil || errors.Is(err, authz.ErrDenied) {
		t.Fatalf("an unreachable graph was not an error: %v", err)
	}
}

func TestARegistryCredentialReferencesAUsableSecret(t *testing.T) {
	f, sec := newRegistryFixture()
	sec.values[ws1+"/s-1"] = "tok"
	sec.managed["s-managed"] = true
	ctx := context.Background()
	c := caller(t, admin, ws1)

	got, err := f.svc.CreateRegistryCredential(ctx, c, "https://GHCR.io/", " bot ", "s-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Registry != "ghcr.io" || got.Username != "bot" || got.SecretID != "s-1" || got.CreatedBy != admin { // pragma: allowlist secret
		t.Fatalf("stored %+v", got)
	}
	refs := sec.refs[RegistrySecretConsumer+"/"+got.ID]
	if len(refs) != 1 || refs[0].SecretID != "s-1" || refs[0].Field != RegistrySecretField { // pragma: allowlist secret
		t.Fatalf("references %v", sec.refs)
	}
	if _, err := f.svc.CreateRegistryCredential(ctx, c, "ghcr.io", "other", "s-1"); !errors.Is(err, domain.ErrRegistryCredentialExists) {
		t.Fatalf("a second credential for one registry: %v", err)
	}

	var invalid *domain.InvalidError
	for name, call := range map[string]func() error{
		"bad registry": func() error {
			_, err := f.svc.CreateRegistryCredential(ctx, c, "ghcr.io/acme", "bot", "s-1")
			return err
		},
		"no username":    func() error { _, err := f.svc.CreateRegistryCredential(ctx, c, "quay.io", " ", "s-1"); return err },
		"unknown secret": func() error { _, err := f.svc.CreateRegistryCredential(ctx, c, "quay.io", "bot", "s-404"); return err },
	} {
		if err := call(); !errors.As(err, &invalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := f.svc.CreateRegistryCredential(ctx, c, "quay.io", "bot", "s-managed"); !errors.Is(err, authz.ErrDenied) {
		t.Fatalf("a platform-managed secret was accepted: %v", err)
	}
	if len(f.store.creds) != 1 {
		t.Fatalf("refused credentials were stored: %v", f.store.creds)
	}
}

func TestPullAuthReadsTheSecretWhenTheWorkloadStarts(t *testing.T) {
	f, sec := newRegistryFixture()
	sec.values[ws1+"/s-1"] = "tok-1"
	ctx := context.Background()
	cred, err := f.svc.CreateRegistryCredential(ctx, caller(t, admin, ws1), "ghcr.io", "bot", "s-1")
	if err != nil {
		t.Fatal(err)
	}

	auth, err := f.svc.PullAuth(ctx, ws1, "ghcr.io/acme/server:1")
	if err != nil || auth == nil || auth.Registry != "ghcr.io" || auth.Username != "bot" || auth.Password != "tok-1" { // pragma: allowlist secret
		t.Fatalf("auth %v, %v", auth, err)
	}
	sec.values[ws1+"/s-1"] = "tok-2"
	if auth, err = f.svc.PullAuth(ctx, ws1, "ghcr.io/acme/server:1"); err != nil || auth.Password != "tok-2" {
		t.Fatalf("a rotated secret did not reach the next pull: %v, %v", auth, err)
	}

	for _, miss := range []struct{ ws, image string }{{ws1, "quay.io/acme/server"}, {ws1, "acme/server"}, {ws2, "ghcr.io/acme/server:1"}} {
		if auth, err := f.svc.PullAuth(ctx, miss.ws, miss.image); err != nil || auth != nil {
			t.Fatalf("%v: auth %v, %v; want an anonymous pull", miss, auth, err)
		}
	}

	sec.unreadable = true
	if auth, err := f.svc.PullAuth(ctx, ws1, "ghcr.io/acme/server:1"); err == nil || auth != nil {
		t.Fatalf("an unreadable secret fell back to an anonymous pull: %v, %v", auth, err)
	}
	sec.unreadable = false

	if err := f.svc.DeleteRegistryCredential(ctx, caller(t, admin, ws1), cred.ID); err != nil {
		t.Fatal(err)
	}
	if _, staged := sec.refs[RegistrySecretConsumer+"/"+cred.ID]; staged {
		t.Fatalf("a deleted credential still references its secret: %v", sec.refs)
	}
	if auth, err := f.svc.PullAuth(ctx, ws1, "ghcr.io/acme/server:1"); err != nil || auth != nil {
		t.Fatalf("a deleted credential still signs pulls: %v, %v", auth, err)
	}
	if err := f.svc.DeleteRegistryCredential(ctx, caller(t, admin, ws1), cred.ID); !errors.Is(err, domain.ErrRegistryCredentialNotFound) {
		t.Fatalf("deleting twice: %v", err)
	}
}
