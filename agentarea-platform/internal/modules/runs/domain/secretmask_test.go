package domain

import (
	"strings"
	"testing"
)

func TestMaskInlineSecretsMatchesPython(t *testing.T) {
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
		"PGPASSWORD=hunter2 psql":                     "PGPASSWORD=[redacted] psql",
		"AUTHORIZATION: Token abc":                    "AUTHORIZATION: Token [redacted]",
		"x BEARER abcdefgh123":                        "x BEARER [redacted]",
		"apiKey: abc, API_KEY=def":                    "apiKey: [redacted], API_KEY=[redacted]",
		"mariadb -h db -psecret":                      "mariadb -h db -p[redacted]",
		"key AKIA" + strings.Repeat("0A1B", 4):        "key [redacted]",
		"curl --user=bob:pw http://x":                 "curl --user=bob:[redacted] http://x",
	} {
		if got := MaskInlineSecrets(in); got != want {
			t.Errorf("MaskInlineSecrets(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSecretNameIsAboutTheWordNotASubstring(t *testing.T) {
	for _, name := range []string{"max_tokens", "tokens_used", "prompt_tokens", "token_count", "maxTokens", "author", "secretary_name"} {
		if SecretName(name) {
			t.Errorf("%q is not a secret", name)
		}
	}
	for _, name := range []string{"token", "access_token", "refresh-token", "apiKey", "api_key", "x-api-key", "Authorization", "password", "passwd", "client_secret", "credentials", "bearerToken",
		"DBPASSWORD", "accesstoken", "clientsecret", "MYAPIKEY"} {
		if !SecretName(name) {
			t.Errorf("%q is a secret", name)
		}
	}
}
