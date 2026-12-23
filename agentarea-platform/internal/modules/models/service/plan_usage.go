package service

import (
	"context"
	"log/slog"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/models/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/models/transport"
)

// PlanUsage is how much of its ChatGPT plan a configuration's sign-in has
// spent now, everything on that account included. Whoever may read the
// configuration may read it.
func (s *Service) PlanUsage(ctx context.Context, id uuid.UUID) (api.PlanQuota, error) {
	ws, userID, err := caller(ctx)
	if err != nil {
		return api.PlanQuota{}, err
	}
	v, ok, err := s.view(ctx, ws, id)
	if err != nil {
		return api.PlanQuota{}, err
	}
	if !ok || v.PlatformManaged() {
		return api.PlanQuota{}, &HTTPError{Status: 404, Detail: "Provider configuration not found"}
	}
	if v.Spec == nil || !signsIn(v.Spec.Auth) {
		return api.PlanQuota{}, &BadRequestError{Detail: "This provider does not run on a ChatGPT plan"}
	}
	name := str(v.APIKey)
	stored := ""
	if name != "" {
		if stored, err = s.readSecret(ctx, ws, userID, name); err != nil {
			return api.PlanQuota{}, err
		}
	}
	t, err := s.chatGPTAccess(ctx, ws, userID, name, stored)
	if err != nil {
		return api.PlanQuota{}, planUsageError(ctx, id, err)
	}
	q, err := transport.ChatGPTPlanUsage(ctx, s.roundTripper(str(v.ManagedBy)), str(v.Spec.BaseURL), t)
	if err != nil {
		return api.PlanQuota{}, planUsageError(ctx, id, err)
	}
	return q, nil
}

// planUsageError answers a refused sign-in as 409 in its own words, and any
// other failure as ChatGPT's (502).
func planUsageError(ctx context.Context, id uuid.UUID, err error) error {
	slog.WarnContext(ctx, "ChatGPT plan usage was not read", "provider_config_id", id.String(),
		"error_type", transport.PyType(err), "error", err)
	if transport.PyType(err) == "ChatGPTSignInError" {
		return &HTTPError{Status: 409, Detail: err.Error()}
	}
	return &HTTPError{Status: 502, Detail: "ChatGPT did not answer how much of the plan is left"}
}
