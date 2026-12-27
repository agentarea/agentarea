// Package handlers of dataplanes: the workspace's management routes
// (generated strict server), and the routes a machine calls: join and its
// socket, and the forward between control-plane processes.
package handlers

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	gen "github.com/agentarea/agentarea/agentarea-platform/api/openapi/dataplanes"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/service"
)

// Server implements the management routes.
type Server struct{ svc *service.Service }

var _ gen.StrictServerInterface = (*Server)(nil)

// New builds the server.
func New(svc *service.Service) *Server { return &Server{svc: svc} }

func caller(ctx context.Context) (authn.Caller, error) {
	c, ok := authn.CallerFrom(ctx)
	if !ok {
		return authn.Caller{}, authn.ErrWorkspaceNotSelected
	}
	return c, nil
}

// MapError renders the module's errors.
func MapError(err error) (*httpx.Error, bool) {
	var invalid *domain.InvalidError
	switch {
	case errors.As(err, &invalid):
		return httpx.HTTPError(http.StatusBadRequest, invalid.Msg), true
	case errors.Is(err, domain.ErrJoinTokenNotFound), errors.Is(err, domain.ErrDataplaneNotFound),
		errors.Is(err, domain.ErrRegistryCredentialNotFound):
		return httpx.HTTPError(http.StatusNotFound, err.Error()), true
	case errors.Is(err, domain.ErrRegistryCredentialExists), errors.Is(err, domain.ErrMachineLimit):
		return httpx.HTTPError(http.StatusConflict, err.Error()), true
	case errors.Is(err, domain.ErrOff):
		return httpx.HTTPError(http.StatusConflict, domain.ErrOff.Error()), true
	case errors.Is(err, domain.ErrOffHere):
		return httpx.HTTPError(http.StatusConflict, domain.ErrOffHere.Error()), true
	case service.IsRefused(err):
		return httpx.HTTPError(http.StatusUnauthorized, "data plane credential refused"), true
	case errors.Is(err, authz.ErrDenied):
		return httpx.HTTPError(http.StatusForbidden, "Permission denied"), true
	}
	return nil, false
}

func uid(id string) openapi_types.UUID { return uuid.MustParse(id) }

func optUID(id string) *openapi_types.UUID {
	if id == "" {
		return nil
	}
	u := uid(id)
	return &u
}

func tokenOut(t domain.JoinToken) gen.DataplaneJoinTokenResponse {
	return gen.DataplaneJoinTokenResponse{Id: uid(t.ID), Name: t.Name, Prefix: t.Prefix, CreatedBy: t.CreatedBy,
		CreatedAt: t.CreatedAt, ExpiresAt: t.ExpiresAt, RevokedAt: t.RevokedAt, MaxUses: t.MaxUses, Uses: t.Uses}
}

func machineOut(m service.Machine) gen.DataplaneResponse {
	return gen.DataplaneResponse{Id: uid(m.ID), Name: m.Name,
		Version: m.Version, Backend: m.Backend, Connected: m.Connected, CreatedAt: m.CreatedAt, LastSeenAt: m.LastSeenAt,
		RevokedAt: m.RevokedAt, JoinTokenId: optUID(m.JoinTokenID), Roles: nonNilNames(m.Roles), Harnesses: nonNilNames(m.Harnesses), OwnerId: optString(m.OwnerID)}
}

func optString(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}

func nonNilNames(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

var errNoBody = &domain.InvalidError{Msg: "the request needs a JSON body"}

func (s *Server) ListDataplanesV1DataplanesGet(ctx context.Context, _ gen.ListDataplanesV1DataplanesGetRequestObject) (gen.ListDataplanesV1DataplanesGetResponseObject, error) {
	c, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	all, err := s.svc.ListDataplanes(ctx, c)
	if err != nil {
		return nil, err
	}
	out := make(gen.ListDataplanesV1DataplanesGet200JSONResponse, 0, len(all))
	for _, m := range all {
		out = append(out, machineOut(m))
	}
	return out, nil
}

func (s *Server) RevokeDataplaneV1DataplanesDataplaneIdDelete(ctx context.Context, req gen.RevokeDataplaneV1DataplanesDataplaneIdDeleteRequestObject) (gen.RevokeDataplaneV1DataplanesDataplaneIdDeleteResponseObject, error) {
	c, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.svc.RevokeDataplane(ctx, c, req.DataplaneId.String()); err != nil {
		return nil, err
	}
	return gen.RevokeDataplaneV1DataplanesDataplaneIdDelete204Response{}, nil
}

func (s *Server) ListDataplaneJoinTokensV1DataplanesJoinTokensGet(ctx context.Context, _ gen.ListDataplaneJoinTokensV1DataplanesJoinTokensGetRequestObject) (gen.ListDataplaneJoinTokensV1DataplanesJoinTokensGetResponseObject, error) {
	c, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	all, err := s.svc.ListJoinTokens(ctx, c)
	if err != nil {
		return nil, err
	}
	out := make(gen.ListDataplaneJoinTokensV1DataplanesJoinTokensGet200JSONResponse, 0, len(all))
	for _, t := range all {
		out = append(out, tokenOut(t))
	}
	return out, nil
}

func (s *Server) CreateDataplaneJoinTokenV1DataplanesJoinTokensPost(ctx context.Context, req gen.CreateDataplaneJoinTokenV1DataplanesJoinTokensPostRequestObject) (gen.CreateDataplaneJoinTokenV1DataplanesJoinTokensPostResponseObject, error) {
	c, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errNoBody
	}
	spec := domain.NewJoinToken{Name: req.Body.Name, ExpiresAt: req.Body.ExpiresAt, MaxUses: req.Body.MaxUses,
		Personal: req.Body.Personal != nil && *req.Body.Personal}
	t, secret, err := s.svc.CreateJoinToken(ctx, c, spec)
	if err != nil {
		return nil, err
	}
	o := tokenOut(t)
	return gen.CreateDataplaneJoinTokenV1DataplanesJoinTokensPost201JSONResponse{Id: o.Id, Name: o.Name, Prefix: o.Prefix,
		CreatedBy: o.CreatedBy, CreatedAt: o.CreatedAt, ExpiresAt: o.ExpiresAt, RevokedAt: o.RevokedAt,
		MaxUses: o.MaxUses, Uses: o.Uses, Token: secret}, nil
}

func (s *Server) RevokeDataplaneJoinTokenV1DataplanesJoinTokensTokenIdDelete(ctx context.Context, req gen.RevokeDataplaneJoinTokenV1DataplanesJoinTokensTokenIdDeleteRequestObject) (gen.RevokeDataplaneJoinTokenV1DataplanesJoinTokensTokenIdDeleteResponseObject, error) {
	c, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.svc.RevokeJoinToken(ctx, c, req.TokenId.String()); err != nil {
		return nil, err
	}
	return gen.RevokeDataplaneJoinTokenV1DataplanesJoinTokensTokenIdDelete204Response{}, nil
}

func credentialOut(c domain.RegistryCredential) gen.DataplaneRegistryCredentialResponse {
	return gen.DataplaneRegistryCredentialResponse{Id: uid(c.ID), Registry: c.Registry, Username: c.Username, SecretId: uid(c.SecretID),
		CreatedBy: c.CreatedBy, CreatedAt: c.CreatedAt}
}

func (s *Server) ListDataplaneRegistryCredentialsV1DataplanesRegistryCredentialsGet(ctx context.Context, _ gen.ListDataplaneRegistryCredentialsV1DataplanesRegistryCredentialsGetRequestObject) (gen.ListDataplaneRegistryCredentialsV1DataplanesRegistryCredentialsGetResponseObject, error) {
	c, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	all, err := s.svc.ListRegistryCredentials(ctx, c)
	if err != nil {
		return nil, err
	}
	out := make(gen.ListDataplaneRegistryCredentialsV1DataplanesRegistryCredentialsGet200JSONResponse, 0, len(all))
	for _, cred := range all {
		out = append(out, credentialOut(cred))
	}
	return out, nil
}

func (s *Server) CreateDataplaneRegistryCredentialV1DataplanesRegistryCredentialsPost(ctx context.Context, req gen.CreateDataplaneRegistryCredentialV1DataplanesRegistryCredentialsPostRequestObject) (gen.CreateDataplaneRegistryCredentialV1DataplanesRegistryCredentialsPostResponseObject, error) {
	c, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errNoBody
	}
	cred, err := s.svc.CreateRegistryCredential(ctx, c, req.Body.Registry, req.Body.Username, req.Body.SecretId.String())
	if err != nil {
		return nil, err
	}
	return gen.CreateDataplaneRegistryCredentialV1DataplanesRegistryCredentialsPost201JSONResponse(credentialOut(cred)), nil
}

func (s *Server) DeleteDataplaneRegistryCredentialV1DataplanesRegistryCredentialsCredentialIdDelete(ctx context.Context, req gen.DeleteDataplaneRegistryCredentialV1DataplanesRegistryCredentialsCredentialIdDeleteRequestObject) (gen.DeleteDataplaneRegistryCredentialV1DataplanesRegistryCredentialsCredentialIdDeleteResponseObject, error) {
	c, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.svc.DeleteRegistryCredential(ctx, c, req.CredentialId.String()); err != nil {
		return nil, err
	}
	return gen.DeleteDataplaneRegistryCredentialV1DataplanesRegistryCredentialsCredentialIdDelete204Response{}, nil
}
