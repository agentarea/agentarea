package service

import (
	"strings"
	"unicode"
)

// removedMarker replaces the value of a field scrubEventData removes.
const removedMarker = "[removed]"

// isSecretField is the rule for event bodies: a whole word at the end of the name, never a
// substring, so author, keyword or the OAuth code survive. One word ends a credential name
// (api_token, clientSecret, password), or two do (api_key, x-api-key, private_key).
func isSecretField(name string) bool {
	words := fieldWords(name)
	n := len(words)
	if n == 0 {
		return false
	}
	switch words[n-1] {
	case "token", "secret", "password", "passwd", "passphrase", "apikey", "authorization", "cookie":
		return true
	case "key":
		if n > 1 {
			switch words[n-2] {
			case "api", "private", "secret", "access":
				return true
			}
		}
	}
	return false
}

// fieldWords splits snake_case, kebab-case and camelCase into lower-case words.
func fieldWords(name string) []string {
	var words []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			words = append(words, strings.ToLower(string(cur)))
			cur = cur[:0]
		}
	}
	rs := []rune(name)
	for i, r := range rs {
		switch {
		case !unicode.IsLetter(r) && !unicode.IsDigit(r):
			flush()
		case unicode.IsUpper(r) && len(cur) > 0 && (unicode.IsLower(cur[len(cur)-1]) ||
			(i+1 < len(rs) && unicode.IsLower(rs[i+1]))):
			flush()
			cur = append(cur, r)
		default:
			cur = append(cur, r)
		}
	}
	flush()
	return words
}

// scrubEventData is what of an event reaches an agent or a model: a copy in which the value of
// every field named like a credential, at any depth and inside arrays, is removedMarker.
func scrubEventData(data map[string]any) map[string]any {
	if data == nil {
		return nil
	}
	out, _ := scrubValue(data).(map[string]any)
	return out
}

func scrubValue(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, val := range t {
			if val != nil && isSecretField(k) {
				out[k] = removedMarker
				continue
			}
			out[k] = scrubValue(val)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, val := range t {
			out[i] = scrubValue(val)
		}
		return out
	default:
		return v
	}
}

// removedFields counts the values scrubEventData replaced.
func removedFields(v any) int {
	switch t := v.(type) {
	case map[string]any:
		n := 0
		for k, val := range t {
			if val == removedMarker && isSecretField(k) {
				n++
				continue
			}
			n += removedFields(val)
		}
		return n
	case []any:
		n := 0
		for _, val := range t {
			n += removedFields(val)
		}
		return n
	default:
		return 0
	}
}
