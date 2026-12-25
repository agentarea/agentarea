package authn

import (
	"regexp"
	"strings"
	"testing"
)

func TestNewAPIKeyIsPrefixedBase62WithAChecksum(t *testing.T) {
	shape := regexp.MustCompile(`^sk_aa_[0-9A-Za-z]{49}$`)
	seen := map[string]bool{}
	for range 200 {
		token, prefix, hash, err := NewAPIKey()
		if err != nil {
			t.Fatal(err)
		}
		if !shape.MatchString(token) {
			t.Fatalf("shape %q", token)
		}
		if prefix != token[:APIKeyPrefixLength] || hash != HashAPIKey(token) {
			t.Fatalf("prefix %q hash %q of %q", prefix, hash, token)
		}
		if !IsAPIKey(token) || !WellFormedAPIKey(token) {
			t.Fatalf("%q is not a well-formed key", token)
		}
		if seen[token] {
			t.Fatalf("%q minted twice", token)
		}
		seen[token] = true
	}
}

func TestWellFormedAPIKeyRefusesATypoOrATruncation(t *testing.T) {
	token, _, _, err := NewAPIKey()
	if err != nil {
		t.Fatal(err)
	}
	flip := func(i int) string {
		c := byte('a')
		if token[i] == 'a' {
			c = 'b'
		}
		return token[:i] + string(c) + token[i+1:]
	}
	models, start, hash, err := NewModelsKey()
	if err != nil || !IsAPIKey(models) || !WellFormedAPIKey(models) || strings.HasPrefix(models, APIKeyPrefix) || !strings.HasPrefix(models, start) || hash != HashAPIKey(models) {
		t.Fatalf("models key %q %q %v", models, start, err)
	}
	for _, bad := range []string{flip(10), flip(len(token) - 1), token[:len(token)-1], token + "0", APIKeyPrefix, strings.Replace(token, "sk_aa_", "sk_ab_", 1)} {
		if WellFormedAPIKey(bad) {
			t.Fatalf("%q passed as well-formed", bad)
		}
	}
}

func TestALegacyKeyIsStillAKey(t *testing.T) {
	legacy := "aat_YxHz7wjfSq-aJp1UUSajhWXq9NN8SnuSh1bSh-dBJOo" // pragma: allowlist secret
	if !IsAPIKey(legacy) || !WellFormedAPIKey(legacy) {
		t.Fatalf("legacy key %q refused", legacy)
	}
	for _, other := range []string{"eyJhbGciOiJFUzI1NiJ9.x.y", "ory_at_abc", "sk-ant-api03-x"} {
		if IsAPIKey(other) {
			t.Fatalf("%q taken for an API key", other)
		}
	}
}
