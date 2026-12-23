package transport

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/netguard"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/models/api"
)

// ChatGPTPlanUsage asks the ChatGPT backend how much of the plan's windows the
// account has spent, as the Codex CLI's /status does (codex-rs
// rate_limit_status_url). It spends none of the plan. baseURL is the model
// calls' address, whose /codex the usage endpoint sits beside.
func ChatGPTPlanUsage(ctx context.Context, rt http.RoundTripper, baseURL string, t ChatGPTTokens) (api.PlanQuota, error) {
	ctx, cancel := context.WithTimeout(ctx, chatGPTTimeout)
	defer cancel()
	url := strings.TrimSuffix(strings.TrimRight(baseURL, "/"), "/codex") + "/wham/usage"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return api.PlanQuota{}, netguard.SafeURLError(err)
	}
	for k, v := range chatGPTHeaders(t.AccountID) {
		req.Header.Set(k, v)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+t.AccessToken)
	resp, err := (&http.Client{Transport: rt, CheckRedirect: NoRedirects}).Do(req)
	if err != nil {
		return api.PlanQuota{}, classifyTransport(err, "read")
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, chatGPTBodyLimit))
	if err != nil {
		return api.PlanQuota{}, classifyTransport(err, "read")
	}
	if resp.StatusCode != http.StatusOK {
		return api.PlanQuota{}, &ProviderHTTPError{StatusCode: resp.StatusCode, ProviderMessage: errorBodyMessage(raw)}
	}
	type window struct {
		UsedPercent   *float64 `json:"used_percent"`
		WindowSeconds int64    `json:"limit_window_seconds"`
		ResetAt       *int64   `json:"reset_at"`
	}
	var out struct {
		RateLimit struct {
			Primary   *window `json:"primary_window"`
			Secondary *window `json:"secondary_window"`
		} `json:"rate_limit"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return api.PlanQuota{}, &ProviderHTTPError{StatusCode: http.StatusBadGateway, ProviderMessage: "the plan usage answer is unreadable"}
	}
	read := func(w *window) *api.QuotaWindow {
		if w == nil || w.UsedPercent == nil {
			return nil
		}
		q := &api.QuotaWindow{UsedPercent: *w.UsedPercent, ResetsAt: w.ResetAt}
		if w.WindowSeconds > 0 {
			minutes := w.WindowSeconds / 60
			q.WindowMinutes = &minutes
		}
		return q
	}
	q := quota(read(out.RateLimit.Primary), read(out.RateLimit.Secondary))
	if q == nil {
		return api.PlanQuota{}, &ProviderHTTPError{StatusCode: http.StatusBadGateway, ProviderMessage: "the plan usage answer names no window"}
	}
	return *q, nil
}
