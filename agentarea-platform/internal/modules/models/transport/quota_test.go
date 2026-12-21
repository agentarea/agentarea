package transport

import (
	"net/http"
	"testing"
)

func TestCodexHeadersReadAsThePlansQuota(t *testing.T) {
	h := http.Header{}
	h.Set("x-codex-primary-used-percent", "37.5")
	h.Set("x-codex-primary-window-minutes", "300")
	h.Set("x-codex-primary-reset-at", "1766400000")
	h.Set("x-codex-secondary-used-percent", "12")
	h.Set("x-codex-secondary-window-minutes", "10080")
	q := codexQuotaFromHeaders(h)
	if q == nil || q.Limit != "codex" || q.Primary == nil || q.Secondary == nil {
		t.Fatalf("quota = %+v", q)
	}
	if q.Primary.UsedPercent != 37.5 || *q.Primary.WindowMinutes != 300 || *q.Primary.ResetsAt != 1766400000 {
		t.Errorf("primary = %+v", *q.Primary)
	}
	if q.Secondary.UsedPercent != 12 || *q.Secondary.WindowMinutes != 10080 || q.Secondary.ResetsAt != nil {
		t.Errorf("secondary = %+v", *q.Secondary)
	}
}

func TestNoCodexHeadersIsNoQuota(t *testing.T) {
	h := http.Header{}
	h.Set("x-codex-primary-used-percent", "not a number")
	if q := codexQuotaFromHeaders(h); q != nil {
		t.Errorf("quota = %+v", q)
	}
}

func TestACodexRateLimitsEventReadsAsThePlansQuota(t *testing.T) {
	event, _, _ := decodeObject(`{"type":"codex.rate_limits","rate_limits":{"primary":{"used_percent":100,"window_minutes":300,"reset_at":1766400000},"secondary":{"used_percent":41.2}}}`)
	q := codexQuotaFromEvent(event)
	if q == nil || q.Primary == nil || q.Primary.UsedPercent != 100 || *q.Primary.ResetsAt != 1766400000 || q.Secondary.UsedPercent != 41.2 {
		t.Fatalf("quota = %+v", q)
	}
}
