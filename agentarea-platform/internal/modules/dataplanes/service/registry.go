package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	ksecrets "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/secrets"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/domain"
)

// A registry credential's reference to its secret (secret_references).
const (
	RegistrySecretConsumer = "dataplane_registry" // pragma: allowlist secret
	RegistrySecretField    = "password"           // pragma: allowlist secret
)

// ErrNoSecrets is a registry credential write with no secret catalog wired.
var ErrNoSecrets = errors.New("dataplanes: registry credential writes need the secret catalog")

func (s *Service) secretUse(c authn.Caller) (SecretUse, error) {
	if s.d.Secrets == nil { // pragma: allowlist secret
		return nil, ErrNoSecrets
	}
	return s.d.Secrets(c.Workspace, ksecrets.Actor{UserID: c.UserID, GraphSubject: c.GraphSubject()}), nil
}

// CreateRegistryCredential registers how the workspace's machines pull from
// registry: as username, with the password or token the workspace secret
// secretID holds. The caller must be allowed to use that secret.
func (s *Service) CreateRegistryCredential(ctx context.Context, c authn.Caller, registry, username, secretID string) (domain.RegistryCredential, error) {
	if err := s.requireManage(ctx, c); err != nil {
		return domain.RegistryCredential{}, err
	}
	host, err := api.NormalizeRegistry(registry)
	if err != nil {
		return domain.RegistryCredential{}, &domain.InvalidError{Msg: err.Error()}
	}
	username = strings.TrimSpace(username)
	if username == "" || len(username) > 255 {
		return domain.RegistryCredential{}, &domain.InvalidError{Msg: "a registry credential needs a username of at most 255 characters"}
	}
	sec, err := s.secretUse(c)
	if err != nil {
		return domain.RegistryCredential{}, err
	}
	got, err := sec.GetForUse(ctx, secretID)
	switch {
	case errors.Is(err, ksecrets.ErrNotFound):
		return domain.RegistryCredential{}, &domain.InvalidError{Msg: fmt.Sprintf("secret %s is not one of the workspace's secrets", secretID)}
	case errors.Is(err, ksecrets.ErrManaged), errors.Is(err, ksecrets.ErrAccessDenied):
		s.d.Log.WarnContext(ctx, "registry credential refused its secret", "subject", c.GraphSubject(), "secret_id", secretID, "reason", err.Error())
		return domain.RegistryCredential{}, authz.ErrDenied
	case err != nil:
		return domain.RegistryCredential{}, err
	}
	cred := domain.RegistryCredential{ID: uuid.NewString(), WorkspaceID: c.Workspace.ID(), Registry: host, Username: username,
		SecretID: got.ID, CreatedBy: c.UserID, CreatedAt: s.d.Now().UTC()}
	if err := s.d.DB.Write(ctx, c.Workspace, func(ctx context.Context, ss db.Session) error {
		if err := s.d.Store.InsertRegistryCredential(ctx, ss, cred); err != nil {
			return err
		}
		return sec.StageReferences(ctx, ss, RegistrySecretConsumer, cred.ID, []ksecrets.Reference{{SecretID: cred.SecretID, Field: RegistrySecretField}})
	}); err != nil {
		return domain.RegistryCredential{}, err
	}
	s.d.Log.InfoContext(ctx, "registry credential registered", "workspace_id", cred.WorkspaceID, "registry", host, "credential_id", cred.ID, "by", c.UserID)
	return cred, nil
}

// ListRegistryCredentials is the workspace's registry credentials; none
// carries a secret value.
func (s *Service) ListRegistryCredentials(ctx context.Context, c authn.Caller) ([]domain.RegistryCredential, error) {
	if err := s.requireManage(ctx, c); err != nil {
		return nil, err
	}
	ss, done, err := s.d.DB.Read(ctx, c.Workspace)
	if err != nil {
		return nil, err
	}
	defer done()
	return s.d.Store.ListRegistryCredentials(ctx, ss)
}

// DeleteRegistryCredential stops the workspace's machines pulling with the
// credential; its secret is no longer referenced by it.
func (s *Service) DeleteRegistryCredential(ctx context.Context, c authn.Caller, id string) error {
	if err := s.requireManage(ctx, c); err != nil {
		return err
	}
	sec, err := s.secretUse(c)
	if err != nil {
		return err
	}
	return s.d.DB.Write(ctx, c.Workspace, func(ctx context.Context, ss db.Session) error {
		found, err := s.d.Store.DeleteRegistryCredential(ctx, ss, id)
		if err != nil {
			return err
		}
		if !found {
			return domain.ErrRegistryCredentialNotFound
		}
		return sec.StageReferences(ctx, ss, RegistrySecretConsumer, id, nil)
	})
}

// PullAuth is the credential workspaceID registered for image's registry,
// its secret read now so a rotation reaches the next pull; nil when it
// registered none. A credential whose secret cannot be read is an error,
// never an anonymous pull.
func (s *Service) PullAuth(ctx context.Context, workspaceID, image string) (*api.RegistryAuth, error) {
	ws, err := scope.NewWorkspace(workspaceID, "")
	if err != nil {
		return nil, err
	}
	host := api.RegistryHost(image)
	ss, done, err := s.d.DB.Read(ctx, ws)
	if err != nil {
		return nil, err
	}
	cred, found, err := s.d.Store.RegistryCredentialFor(ctx, ss, host)
	done()
	if err != nil {
		return nil, fmt.Errorf("read the registry credential for %s: %w", host, err)
	}
	if !found {
		return nil, nil
	}
	if s.d.SecretValue == nil { // pragma: allowlist secret
		return nil, fmt.Errorf("registry credential %s for %s: no secret resolver is configured", cred.ID, host)
	}
	password, err := s.d.SecretValue(ctx, workspaceID, cred.SecretID)
	if err != nil {
		return nil, fmt.Errorf("resolve the registry credential for %s: %w", host, err)
	}
	s.d.Log.InfoContext(ctx, "registry credential attached to a pull", "workspace_id", workspaceID, "registry", host, "credential_id", cred.ID)
	return &api.RegistryAuth{Registry: host, Username: cred.Username, Password: password}, nil
}
