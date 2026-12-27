// Package mcpwire is what the MCP Streamable HTTP transport (2026-07-28) puts in
// headers, for every module that speaks it. Pure functions, no I/O.
package mcpwire

import (
	"encoding/base64"
	"strings"
	"unicode/utf8"
)

// CodeHeaderMismatch is the server's error for headers that do not match the
// request body, or that it requires and did not get.
const CodeHeaderMismatch = -32020

// EncodeHeaderValue wraps a value that would not survive an HTTP field in the
// =?base64?...?= sentinel.
func EncodeHeaderValue(v string) string {
	safe := v == strings.TrimSpace(v) && (!strings.HasPrefix(v, "=?base64?") || !strings.HasSuffix(v, "?="))
	for _, r := range v {
		if r < 0x20 || r > 0x7e {
			safe = false
			break
		}
	}
	if safe {
		return v
	}
	return "=?base64?" + base64.StdEncoding.EncodeToString([]byte(v)) + "?="
}

// DecodeHeaderValue reads a header value back: a =?base64?...?= value is decoded
// as UTF-8; a malformed one is ok false.
func DecodeHeaderValue(v string) (string, bool) {
	const pre, suf = "=?base64?", "?="
	if !strings.HasPrefix(v, pre) || !strings.HasSuffix(v, suf) || len(v) < len(pre)+len(suf) {
		return v, true
	}
	payload := v[len(pre) : len(v)-len(suf)]
	raw, err := base64.StdEncoding.Strict().DecodeString(payload)
	if err != nil || base64.StdEncoding.EncodeToString(raw) != payload || !utf8.Valid(raw) {
		return "", false
	}
	return string(raw), true
}
