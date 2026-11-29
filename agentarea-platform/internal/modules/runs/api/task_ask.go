package api

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
)

func platformTaskParameter(k string) bool {
	return slices.Contains(ReservedTaskParameters(), k) || slices.Contains(RunReadParameters(), k)
}

// TaskAsk is a saved task's description with the parameters it was run with under it.
func TaskAsk(description string, params map[string]any) (string, error) {
	var names []string
	for k := range params {
		if !platformTaskParameter(k) {
			names = append(names, k)
		}
	}
	if len(names) == 0 {
		return description, nil
	}
	sort.Strings(names)
	lines := make([]string, 0, len(names)+1)
	lines = append(lines, "Parameters:")
	for _, k := range names {
		text, err := parameterText(params[k])
		if err != nil {
			return "", fmt.Errorf("parameter %s: %w", k, err)
		}
		lines = append(lines, fmt.Sprintf("- %s: %s", k, text))
	}
	return description + "\n\n" + strings.Join(lines, "\n"), nil
}

func parameterText(v any) (string, error) {
	if s, ok := v.(string); ok {
		return s, nil
	}
	raw, err := json.Marshal(v)
	return string(raw), err
}
