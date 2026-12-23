package service

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/durable"
	modelsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/models/api"
)

// platformRefusal is a cause of a provider turning the platform's own account away: out of
// credits, its key rejected or over its limit, its usage limit reached. Every run on the
// platform's models stops on it until someone tops up or replaces the key.
func platformRefusal(cause string) bool {
	return cause == "provider_out_of_credits" || cause == "provider_auth" || cause == "usage_limit"
}

// reportPlatformRefusal logs, for the alert that pages the platform's operators, a model
// call the platform's own provider account refused.
func reportPlatformRefusal(ctx context.Context, log *slog.Logger, p Principal, m modelsapi.ResolvedModel, taskID string, err error) {
	if m.ManagedBy != modelsapi.ManagedByPlatform {
		return
	}
	cause, status := modelFailure(err)
	// A 402 the provider lifts by itself still says the account is nearly empty.
	if !platformRefusal(cause) && status != http.StatusPaymentRequired {
		return
	}
	log.ErrorContext(ctx, "platform model provider refused", "fault", "platform", "cause", cause, "status", status,
		"provider_config_id", m.ProviderConfigID, "workspace_id", p.WorkspaceID, "task_id", taskID)
}

// modelFailure is the classified cause and provider HTTP status a model call failed with.
func modelFailure(err error) (string, int) {
	var app *durable.ApplicationError
	if !errors.As(err, &app) {
		return "", 0
	}
	for _, d := range app.Details {
		m, _ := d.(map[string]any)
		f, _ := m["llm_failure"].(map[string]any)
		if cause, ok := f["cause"].(string); ok {
			status, _ := f["status"].(int)
			return cause, status
		}
	}
	return "", 0
}
