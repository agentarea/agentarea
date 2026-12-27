package redact

import (
	"strings"
	"testing"
)

func TestTextMasksOnlyTheSecret(t *testing.T) {
	for in, want := range map[string]string{
		"curl -H 'Authorization: Bearer abcdefgh123'": "curl -H 'Authorization: Bearer [redacted]'",
		"export API_KEY=sk-abcdefghijklmnopqrst":      "export API_KEY=[redacted]",
		`{"password": "hunter2", "user": "bob"}`:      `{"password": "[redacted]", "user": "bob"}`,
		"tool --token xyz --name a":                   "tool --token [redacted] --name a",
		"pre-token=keep":                              "pre-token=[redacted]",
		"git clone https://bob:s3cret@host/repo":      "git clone https://bob:[redacted]@host/repo",
		"curl -u bob:pw http://x":                     "curl -u bob:[redacted] http://x",
		"mysql -h db -psecret":                        "mysql -h db -p[redacted]",
		"sshpass -p hunter2 ssh x":                    "sshpass -p [redacted] ssh x",
		"key ghp_abcdefghijklmnopqrstuvwxyz":          "key [redacted]",
		"nothing to see here":                         "nothing to see here",
		"AUTHORIZATION: Token abc":                    "AUTHORIZATION: Token [redacted]",
		"x BEARER abcdefgh123":                        "x BEARER [redacted]",
		"apiKey: abc, API_KEY=def":                    "apiKey: [redacted], API_KEY=[redacted]",
		`{"apiKey":"abc"}`:                            `{"apiKey":"[redacted]"}`,
		"x-apikey: abc":                               "x-apikey: [redacted]",
		"max_tokens=4096, token_count: 12":            "max_tokens=4096, token_count: 12",
		"mariadb -h db -psecret":                      "mariadb -h db -p[redacted]",
		"key AKIA" + strings.Repeat("0A1B", 4):        "key [redacted]",
		"curl --user=bob:pw http://x":                 "curl --user=bob:[redacted] http://x",
	} {
		if got := Text(in); got != want {
			t.Errorf("Text(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIsSecretNameIsAboutTheWordNotASubstring(t *testing.T) {
	for _, name := range []string{"max_tokens", "tokens_used", "prompt_tokens", "token_count", "maxTokens", "author", "secretary_name"} {
		if IsSecretName(name) {
			t.Errorf("%q is not a secret", name)
		}
	}
	for _, name := range []string{"token", "access_token", "refresh-token", "apiKey", "api_key", "x-api-key", "Authorization", "password", "passwd", "client_secret", "credentials", "bearerToken",
		"DBPASSWORD", "accesstoken", "clientsecret", "MYAPIKEY"} {
		if !IsSecretName(name) {
			t.Errorf("%q is a secret", name)
		}
	}
}
