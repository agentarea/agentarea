package harness

import (
	"math"
	"slices"
	"time"
)

// planUsage is how much of a CLI's subscription is spent, as its provider told
// the CLI. It covers the whole account, not only the turns this machine runs.
type planUsage struct {
	Windows []planWindow `json:"windows"`
	// ReadAt is when the CLI said so, Unix seconds.
	ReadAt int64 `json:"read_at"`
}

// planWindow is one usage window of the subscription.
type planWindow struct {
	WindowMinutes *int64  `json:"window_minutes"`
	UsedPercent   float64 `json:"used_percent"`
	// ResetsAt is when the window starts over, Unix seconds.
	ResetsAt *int64 `json:"resets_at"`
}

// planOf keeps the windows the platform takes: a turn's end must not be refused over a provider's odd number.
func planOf(windows []planWindow, now time.Time) *planUsage {
	windows = slices.DeleteFunc(windows, func(w planWindow) bool {
		return w.UsedPercent < 0 || (w.WindowMinutes != nil && *w.WindowMinutes <= 0)
	})
	if len(windows) == 0 {
		return nil
	}
	return &planUsage{Windows: windows, ReadAt: now.Unix()}
}

func integerOrNil(v any) *int64 {
	f, ok := v.(float64)
	if !ok {
		return nil
	}
	n := int64(f)
	return &n
}

// codexPlan is the plan in Codex's `account/rateLimits/updated`; nil when the
// notification is about another limit than the plan's own.
func codexPlan(params map[string]any, now time.Time) *planUsage {
	limits := obj(params["rateLimits"])
	if id, ok := limits["limitId"].(string); ok && id != kindCodex {
		return nil
	}
	var windows []planWindow
	for _, name := range []string{"primary", "secondary"} {
		w := obj(limits[name])
		if used, ok := w["usedPercent"].(float64); ok {
			windows = append(windows, planWindow{WindowMinutes: integerOrNil(w["windowDurationMins"]), UsedPercent: used,
				ResetsAt: integerOrNil(w["resetsAt"])})
		}
	}
	return planOf(windows, now)
}

// claudePlan is the plan in Claude Code's `rate_limit_event`; nil when the
// account has no plan windows (an API key).
func claudePlan(event map[string]any, now time.Time) *planUsage {
	all := obj(obj(event["rate_limit_info"])["unifiedWindows"])
	var windows []planWindow
	for _, known := range []struct {
		name    string
		minutes int64
	}{{"five_hour", 5 * 60}, {"seven_day", 7 * 24 * 60}} {
		w := obj(all[known.name])
		if used, ok := w["utilization"].(float64); ok {
			windows = append(windows, planWindow{WindowMinutes: &known.minutes, UsedPercent: math.Round(used*1e4) / 1e2,
				ResetsAt: integerOrNil(w["resetsAt"])})
		}
	}
	return planOf(windows, now)
}
