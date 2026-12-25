package handlers

import (
	"errors"
	"net/http"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/durable"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	modelsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/models/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/service"
)

// openAIError is e as the "error" member OpenAI's clients read.
func openAIError(e *httpx.Error) (string, any) {
	typ := "invalid_request_error"
	switch {
	case e.Status == http.StatusUnauthorized:
		typ = "authentication_error"
	case e.Status == http.StatusPaymentRequired:
		typ = "insufficient_quota"
	case e.Status == http.StatusForbidden:
		typ = "permission_error"
	case e.Status == http.StatusTooManyRequests:
		typ = "rate_limit_error"
	case e.Status >= http.StatusInternalServerError:
		typ = "api_error"
	}
	return "error", map[string]any{"message": e.Detail, "type": typ, "param": nil, "code": e.Code}
}

// callProblem is a failed model call as an HTTP error. A provider that refused
// our credentials is a bad gateway, not a 401: the app's own key is fine.
func callProblem(err error) error {
	if errors.Is(err, modelsapi.ErrNotFound) {
		return httpx.NewError(http.StatusNotFound, "model_not_found", "The workspace has no such chat model for apps; GET /llm/models lists them").Wrap(err)
	}
	if errors.Is(err, modelsapi.ErrRefused) {
		return httpx.NewError(http.StatusBadRequest, "model_unavailable", err.Error()).Wrap(err)
	}
	if errors.Is(err, service.ErrNoUsage) {
		return httpx.NewError(http.StatusBadGateway, "incomplete_answer", "The model provider cut the answer off or did not report its usage").Wrap(err)
	}
	app, ok := errors.AsType[*durable.ApplicationError](err)
	if !ok {
		return err
	}
	switch app.Type {
	case "SpendCapReachedError":
		return httpx.NewError(http.StatusPaymentRequired, "spend_cap_reached", app.Message).Wrap(err)
	case "EscalationRequiredError":
		return httpx.NewError(http.StatusForbidden, "approval_required", app.Message).Wrap(err)
	case "ReasoningSettingError":
		return httpx.NewError(http.StatusBadRequest, "unsupported_setting", app.Message).Wrap(err)
	case "GovernanceDeniedError":
		return deniedProblem(app).Wrap(err)
	}
	failure := member(app.Details, "llm_failure")
	cause, _ := failure["cause"].(string)
	message, _ := failure["message"].(string)
	if cause == "" {
		return httpx.NewError(http.StatusBadGateway, "provider_error", "The model call failed").Wrap(err)
	}
	return httpx.NewError(failureStatus(cause), cause, message).Wrap(err)
}

func failureStatus(cause string) int {
	switch cause {
	case "context_window_exceeded", "provider_bad_request", "provider_content_policy":
		return http.StatusBadRequest
	case "rate_limited", "usage_limit":
		return http.StatusTooManyRequests
	case "timeout":
		return http.StatusGatewayTimeout
	case "pricing_unavailable":
		return http.StatusServiceUnavailable
	}
	return http.StatusBadGateway
}

// deniedProblem is billing or the plan refusing the call: something to pay for,
// unless billing itself does not answer.
func deniedProblem(app *durable.ApplicationError) *httpx.Error {
	reason, code := app.Message, "denied"
	if len(app.Details) > 0 {
		d, _ := app.Details[0].(map[string]any)
		if s, ok := d["reason"].(string); ok && s != "" {
			reason = s
		}
		meta, _ := d["metadata"].(map[string]any)
		if s, ok := meta["entitlement_code"].(string); ok && s != "" {
			code = s
		}
	}
	switch code {
	case "billing_unavailable":
		return httpx.NewError(http.StatusServiceUnavailable, code, reason)
	case "model_unpriced":
		return httpx.NewError(http.StatusBadRequest, code, reason)
	}
	return httpx.NewError(http.StatusPaymentRequired, code, reason)
}

func member(details []any, key string) map[string]any {
	if len(details) == 0 {
		return nil
	}
	d, _ := details[0].(map[string]any)
	m, _ := d[key].(map[string]any)
	return m
}
