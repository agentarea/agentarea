package transport

import (
	"context"
	"errors"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/durable"
)

const usageLimitBody = `{"error":{"type":"usage_limit_reached","message":"The usage limit has been reached","plan_type":"plus","resets_at":1796605380}}`

func TestAUsageLimitAnswerCarriesWhenTheLimitResets(t *testing.T) {
	srv, _ := serveRaw(t, 429, usageLimitBody)
	_, err := runStream(context.Background(), chatGPTModel(t, srv.URL), Request{Messages: nil})
	var h *ProviderHTTPError
	if !errors.As(err, &h) || h.StatusCode != 429 || h.ResetsAt != 1796605380 {
		t.Fatalf("err = %#v", err)
	}
}

func TestARateLimitWithoutAResetIsNoUsageLimit(t *testing.T) {
	srv, _ := serveRaw(t, 429, `{"error":{"type":"rate_limit_exceeded","message":"slow down","resets_at":1796605380}}`)
	_, err := runStream(context.Background(), chatGPTModel(t, srv.URL), Request{Messages: nil})
	var h *ProviderHTTPError
	if !errors.As(err, &h) || h.ResetsAt != 0 {
		t.Fatalf("err = %#v", err)
	}
	if f, _ := Classify(err); f.Cause != "rate_limited" || !f.Retryable {
		t.Fatalf("failure = %+v", f)
	}
}

func TestAUsageLimitIsNotRetriedAndNamesItsReset(t *testing.T) {
	err := &ProviderHTTPError{StatusCode: 429, ProviderMessage: "The usage limit has been reached", ResetsAt: 1796605380}
	f, ok := Classify(err)
	if !ok || f.Cause != "usage_limit" || f.Retryable {
		t.Fatalf("failure = %+v", f)
	}
	var app *durable.ApplicationError
	if !errors.As(CallFailure(err), &app) || !app.NonRetryable || len(app.Details) != 1 {
		t.Fatalf("app = %+v", app)
	}
	detail, _ := app.Details[0].(map[string]any)["llm_failure"].(map[string]any)
	if detail["cause"] != "usage_limit" || detail["resets_at"] != int64(1796605380) || detail["message"] != "The model provider account's usage limit is reached until 2026-12-07 01:03 UTC." {
		t.Fatalf("detail = %+v", detail)
	}
}

func TestAStreamThatEndsOnAUsageLimitCarriesItsReset(t *testing.T) {
	err := responsesError(map[string]any{"type": "usage_limit_reached", "message": "The usage limit has been reached", "resets_at": float64(1796605380)}, "")
	var h *ProviderHTTPError
	if !errors.As(err, &h) || h.StatusCode != 429 || h.ResetsAt != 1796605380 {
		t.Fatalf("err = %#v", err)
	}
}
