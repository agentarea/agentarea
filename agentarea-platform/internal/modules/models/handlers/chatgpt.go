package handlers

import (
	"context"
	"net/http"

	gen "github.com/agentarea/agentarea/agentarea-platform/api/openapi/models"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/models/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/models/service"
)

func (s *Server) StartChatgptSignInV1ProviderConfigsConfigIdChatgptSignInPost(ctx context.Context, r gen.StartChatgptSignInV1ProviderConfigsConfigIdChatgptSignInPostRequestObject) (gen.StartChatgptSignInV1ProviderConfigsConfigIdChatgptSignInPostResponseObject, error) {
	d, err := s.svc.StartChatGPTSignIn(ctx, r.ConfigId)
	if err != nil {
		return nil, err
	}
	return ok(wirejson.Object{
		{Key: "user_code", Value: d.UserCode},
		{Key: "verification_uri", Value: d.VerificationURL},
		{Key: "interval", Value: d.Interval},
		{Key: "expires_in", Value: service.ChatGPTDeviceCodeSeconds},
	}), nil
}

func (s *Server) CompleteChatgptSignInV1ProviderConfigsConfigIdChatgptSignInCompletePost(ctx context.Context, r gen.CompleteChatgptSignInV1ProviderConfigsConfigIdChatgptSignInCompletePostRequestObject) (gen.CompleteChatgptSignInV1ProviderConfigsConfigIdChatgptSignInCompletePostResponseObject, error) {
	done, err := s.svc.FinishChatGPTSignIn(ctx, r.ConfigId)
	if err != nil {
		return nil, err
	}
	return ok(wirejson.Object{{Key: "signed_in", Value: done}}), nil
}

func (s *Server) GetPlanUsageV1ProviderConfigsConfigIdPlanUsageGet(ctx context.Context, r gen.GetPlanUsageV1ProviderConfigsConfigIdPlanUsageGetRequestObject) (gen.GetPlanUsageV1ProviderConfigsConfigIdPlanUsageGetResponseObject, error) {
	q, err := s.svc.PlanUsage(ctx, r.ConfigId)
	if err != nil {
		return nil, err
	}
	windows := []wirejson.Object{}
	for _, w := range []*api.QuotaWindow{q.Primary, q.Secondary} {
		if w != nil {
			windows = append(windows, wirejson.Object{
				{Key: "used_percent", Value: w.UsedPercent},
				{Key: "window_minutes", Value: w.WindowMinutes},
				{Key: "resets_at", Value: w.ResetsAt},
			})
		}
	}
	return ok(wirejson.Object{{Key: "windows", Value: windows}}), nil
}

func (x response) VisitGetPlanUsageV1ProviderConfigsConfigIdPlanUsageGetResponse(w http.ResponseWriter) error {
	return x.visit(w)
}

func (x response) VisitStartChatgptSignInV1ProviderConfigsConfigIdChatgptSignInPostResponse(w http.ResponseWriter) error {
	return x.visit(w)
}

func (x response) VisitCompleteChatgptSignInV1ProviderConfigsConfigIdChatgptSignInCompletePostResponse(w http.ResponseWriter) error {
	return x.visit(w)
}
