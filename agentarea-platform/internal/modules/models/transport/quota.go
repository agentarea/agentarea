package transport

import (
	"encoding/json"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/models/api"
)

// codexLimit is the rate-limit family a ChatGPT plan reports its Codex usage under.
const codexLimit = "codex"

// codexQuotaFromHeaders is codex-rs parse_default_rate_limit: the x-codex-primary-* and
// x-codex-secondary-* headers of a ChatGPT backend answer; nil when it sends none.
func codexQuotaFromHeaders(h http.Header) *api.PlanQuota {
	window := func(which string) *api.QuotaWindow {
		prefix := "x-" + codexLimit + "-" + which + "-"
		used, ok := headerFloat(h.Get(prefix + "used-percent"))
		if !ok {
			return nil
		}
		return &api.QuotaWindow{UsedPercent: used, WindowMinutes: headerInt(h.Get(prefix + "window-minutes")), ResetsAt: headerInt(h.Get(prefix + "reset-at"))}
	}
	return quota(window("primary"), window("secondary"))
}

// codexQuotaFromEvent is codex-rs parse_rate_limit_event: a codex.rate_limits stream event.
func codexQuotaFromEvent(event map[string]any) *api.PlanQuota {
	limits := fields(event["rate_limits"])
	window := func(which string) *api.QuotaWindow {
		w := fields(limits[which])
		used, ok := jsonFloat(w["used_percent"])
		if !ok {
			return nil
		}
		return &api.QuotaWindow{UsedPercent: used, WindowMinutes: jsonInt(w["window_minutes"]), ResetsAt: jsonInt(w["reset_at"])}
	}
	return quota(window("primary"), window("secondary"))
}

func quota(primary, secondary *api.QuotaWindow) *api.PlanQuota {
	if primary == nil && secondary == nil {
		return nil
	}
	return &api.PlanQuota{Limit: codexLimit, Primary: primary, Secondary: secondary}
}

func headerFloat(v string) (float64, bool) {
	f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}

func headerInt(v string) *int64 {
	i, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	if err != nil {
		return nil
	}
	return &i
}

func jsonFloat(v any) (float64, bool) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	return headerFloat(string(n))
}

func jsonInt(v any) *int64 {
	n, ok := v.(json.Number)
	if !ok {
		return nil
	}
	return headerInt(string(n))
}
