package domain

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const redacted = "[redacted]"

// maskValue is redaction._VALUE.
const maskValue = `(?:"[^"]*"|'[^']*'|[^\s,;&'"}\]]+)`

var (
	maskAuthorization = regexp.MustCompile(`(?i)\b((?:proxy-)?authorization\s*[:=]\s*)(?:(bearer|basic|token|digest)\s+)?([^\s'",]+)`)
	maskBearer        = regexp.MustCompile(`(?i)\b(bearer\s+)([A-Za-z0-9._~+/=-]{8,})`)
	// maskFlag is _FLAG without its (?<![\w-]) lookbehind, checked by hand.
	maskFlag = regexp.MustCompile(`(--?)([A-Za-z][\w-]*)(=|\s+)(` + maskValue + `)`)
	// maskAssignment is _ASSIGNMENT with its \1 backreference spelled out per quote.
	maskAssignment = regexp.MustCompile(`"([A-Za-z_][\w.-]*)"(\s*[:=]\s*)(` + maskValue + `)` +
		`|'([A-Za-z_][\w.-]*)'(\s*[:=]\s*)(` + maskValue + `)` +
		`|([A-Za-z_][\w.-]*)(\s*[:=]\s*)(` + maskValue + `)`)
	maskURLUserinfo = regexp.MustCompile(`(\b[a-zA-Z][\w+.-]*://[^/\s:@]+:)([^/\s@]+)(@)`)
	// maskUserFlag is _USER_FLAG without its (?<!\S) lookbehind, checked by hand.
	maskUserFlag      = regexp.MustCompile(`((?:-u|--user)[\s=]+['"]?[^:\s'"]+:)([^\s'"]+)`)
	maskMySQLPassword = regexp.MustCompile(`(\b(?:mysql|mysqldump|mysqladmin|mariadb)\b[^|;&\n]*?\s-p)(\S+)`)
	maskSSHPass       = regexp.MustCompile(`(\bsshpass\s+-p\s+)(\S+)`)
	maskTokenShapes   = regexp.MustCompile(`\b(?:(?:sk|rk)-[A-Za-z0-9_-]{16,}|gh[pousr]_[A-Za-z0-9]{20,}|xox[abposr]-[A-Za-z0-9-]{10,}|AKIA[0-9A-Z]{16})\b`)
)

// replaceAll is re.sub: repl gets the text and the submatch indexes of each
// match; accept, when set, is a lookbehind on the text before a match, and a
// refused match is retried one character later as Python's engine would.
func replaceAll(re *regexp.Regexp, s string, accept func(before string) bool, repl func(s string, m []int) string) string {
	var b strings.Builder
	last, pos := 0, 0
	for pos <= len(s) {
		loc := re.FindStringSubmatchIndex(s[pos:])
		if loc == nil {
			break
		}
		for i := range loc {
			if loc[i] >= 0 {
				loc[i] += pos
			}
		}
		if accept != nil && !accept(s[:loc[0]]) {
			_, size := utf8.DecodeRuneInString(s[loc[0]:])
			pos = loc[0] + max(size, 1)
			continue
		}
		b.WriteString(s[last:loc[0]])
		b.WriteString(repl(s, loc))
		last = loc[1]
		if loc[1] == loc[0] {
			_, size := utf8.DecodeRuneInString(s[loc[1]:])
			pos = loc[1] + max(size, 1)
		} else {
			pos = loc[1]
		}
	}
	b.WriteString(s[last:])
	return b.String()
}

func group(s string, m []int, i int) string {
	if m[2*i] < 0 {
		return ""
	}
	return s[m[2*i]:m[2*i+1]]
}

func lastRune(s string) (rune, bool) {
	if s == "" {
		return 0, false
	}
	r, _ := utf8.DecodeLastRuneInString(s)
	return r, true
}

func wordRune(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }

func maskedValue(v string) string {
	if len(v) >= 2 && v[0] == v[len(v)-1] && (v[0] == '\'' || v[0] == '"') {
		return v[:1] + redacted + v[:1]
	}
	return redacted
}

// maskNamed is _mask_named: the value group masked when the name group is secret-shaped.
func maskNamed(s string, m []int, nameGroup, valueGroup int) string {
	whole := s[m[0]:m[1]]
	name := strings.ToLower(group(s, m, nameGroup))
	if !SecretName(name) || strings.HasSuffix(name, "authorization") {
		return whole
	}
	start, end := m[2*valueGroup]-m[0], m[2*valueGroup+1]-m[0]
	return whole[:start] + maskedValue(whole[start:end]) + whole[end:]
}

// MaskInlineSecrets is mask_inline_secrets: the secret-shaped parts of a text
// masked in place, everything else kept.
//
// The expressions read a few megabytes a second and the feed masks every tool
// body it shows, so each runs only on a text holding a word it cannot match
// without; most bodies hold none.
func MaskInlineSecrets(text string) string {
	lower := strings.ToLower(text)
	has := func(words ...string) bool {
		return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(lower, w) })
	}
	out := text
	if has("authorization") {
		out = replaceAll(maskAuthorization, out, nil, func(s string, m []int) string {
			scheme := ""
			if g := group(s, m, 2); g != "" {
				scheme = g + " "
			}
			return group(s, m, 1) + scheme + redacted
		})
	}
	if has("bearer") {
		out = replaceAll(maskBearer, out, nil, func(s string, m []int) string { return group(s, m, 1) + redacted })
	}
	// What secretWord and SecretName take for a secret's name.
	if has("authorization", "credential", "passwd", "password", "secret", "token", "apikey") || has("api") && has("key") {
		if has("-") {
			out = replaceAll(maskFlag, out, func(before string) bool {
				r, ok := lastRune(before)
				return !ok || (!wordRune(r) && r != '-')
			}, func(s string, m []int) string { return maskNamed(s, m, 2, 4) })
		}
		out = replaceAll(maskAssignment, out, nil, func(s string, m []int) string {
			switch {
			case m[2] >= 0:
				return maskNamed(s, m, 1, 3)
			case m[8] >= 0:
				return maskNamed(s, m, 4, 6)
			}
			return maskNamed(s, m, 7, 9)
		})
	}
	if has("://") && has("@") {
		out = replaceAll(maskURLUserinfo, out, nil, func(s string, m []int) string { return group(s, m, 1) + redacted + group(s, m, 3) })
	}
	if has("-u") {
		out = replaceAll(maskUserFlag, out, func(before string) bool {
			r, ok := lastRune(before)
			return !ok || unicode.IsSpace(r)
		}, func(s string, m []int) string { return group(s, m, 1) + redacted })
	}
	if has("mysql", "mariadb") {
		out = replaceAll(maskMySQLPassword, out, nil, func(s string, m []int) string { return group(s, m, 1) + redacted })
	}
	if has("sshpass") {
		out = replaceAll(maskSSHPass, out, nil, func(s string, m []int) string { return group(s, m, 1) + redacted })
	}
	if has("sk-", "rk-", "ghp_", "gho_", "ghu_", "ghs_", "ghr_", "xox", "akia") {
		out = maskTokenShapes.ReplaceAllString(out, redacted)
	}
	return out
}

// secretWord reports a word that names a secret in a key: its value is masked.
// A name written as one word (`DBPASSWORD`, `accesstoken`) ends in one.
func secretWord(w string) bool {
	switch w {
	case "authorization", "credential", "credentials":
		return true
	}
	return slices.ContainsFunc([]string{"passwd", "password", "secret", "token", "apikey"},
		func(end string) bool { return strings.HasSuffix(w, end) })
}

// nameWords splits a key into its lower-case words: `x-api-key`, `apiKey` and
// `api_key` are all "api", "key".
func nameWords(name string) []string {
	var words []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			words = append(words, strings.ToLower(string(cur)))
			cur = cur[:0]
		}
	}
	prevLower := false
	for _, r := range name {
		switch {
		case r == '_' || r == '-' || r == '.' || r == ' ':
			flush()
			prevLower = false
			continue
		case unicode.IsUpper(r) && prevLower:
			flush()
		}
		cur = append(cur, r)
		prevLower = unicode.IsLower(r) || unicode.IsDigit(r)
	}
	flush()
	return words
}

// SecretName reports a key whose value is a secret, by its words: `token`
// and `access_token` are, `max_tokens` and `token_count` are not.
func SecretName(name string) bool {
	words := nameWords(name)
	for i, w := range words {
		if secretWord(w) {
			if w == "token" && i+1 < len(words) && words[i+1] == "count" {
				continue
			}
			return true
		}
		if w == "api" && i+1 < len(words) && words[i+1] == "key" {
			return true
		}
	}
	return false
}

// RevealToolValue is reveal_tool_value: the value whole, a secret-shaped key's
// value and the secrets inside a text masked.
func RevealToolValue(value any, field string) any {
	return reveal(value, field, 0)
}

func reveal(value any, field string, depth int) any {
	if depth >= 10 {
		return "[nested value omitted from event log]"
	}
	if field != "" && SecretName(field) {
		return redacted
	}
	switch v := value.(type) {
	case string:
		return MaskInlineSecrets(v)
	case []byte:
		return fmt.Sprintf("[%d bytes]", len(v))
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, x := range v {
			out[k] = reveal(x, k, depth+1)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = reveal(x, "", depth+1)
		}
		return out
	case nil, bool, int, int64, float64, json.Number:
		return v
	}
	return fmt.Sprintf("[%T omitted from event log]", value)
}
