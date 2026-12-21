package domain

import "fmt"

// EnsureTerminalMessage gives terminal task events a user-facing message
// (and reason for failed and cancelled); an existing message is kept.
func EnsureTerminalMessage(eventType string, data map[string]any) map[string]any {
	if !Terminal(eventType) {
		return data
	}
	if eventType == EventTaskCompleted {
		if truthy(data["message"]) {
			return data
		}
		final := firstTruthyString(data["final_response"], data["result"])
		if final == "" {
			final = "Task completed."
		}
		data["message"] = final
		return data
	}
	reason := firstTruthyString(data["reason"], data["error"], data["blocked_reason"], data["error_type"])
	if reason == "" {
		if eventType == EventTaskFailed {
			reason = "Task failed."
		} else {
			reason = "Task cancelled."
		}
	}
	if _, ok := data["reason"]; !ok {
		data["reason"] = reason
	}
	if !truthy(data["message"]) {
		data["message"] = reason
	}
	return data
}

func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case string:
		return x != ""
	case bool:
		return x
	case int:
		return x != 0
	case int64:
		return x != 0
	case float64:
		return x != 0
	case *string:
		return x != nil && *x != ""
	}
	return true
}

func firstTruthyString(values ...any) string {
	for _, v := range values {
		if !truthy(v) {
			continue
		}
		switch x := v.(type) {
		case string:
			return x
		case *string:
			return *x
		default:
			return fmt.Sprint(x)
		}
	}
	return ""
}
