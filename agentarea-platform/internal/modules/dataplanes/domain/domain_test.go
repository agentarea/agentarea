package domain

import (
	"strings"
	"testing"
	"time"
)

func TestSecretsAreKindPrefixedAndHashedNotStored(t *testing.T) {
	token, prefix, hash, err := NewSecret(JoinTokenKind)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(token, JoinTokenKind) || !strings.HasPrefix(token, prefix) || len(prefix) >= len(token) {
		t.Fatalf("token %q prefix %q", token, prefix)
	}
	if hash == token || hash != HashSecret(token) || len(hash) != 64 {
		t.Fatalf("hash %q", hash)
	}
	other, _, _, err := NewSecret(JoinTokenKind)
	if err != nil || other == token {
		t.Fatalf("two tokens alike: %v", err)
	}
	key, _, _, err := NewSecret(KeyKind)
	if err != nil || !strings.HasPrefix(key, KeyKind) {
		t.Fatalf("key %q %v", key, err)
	}
}

func TestSecretKindIsRequired(t *testing.T) {
	token, _, _, _ := NewSecret(JoinTokenKind)
	key, _, _, _ := NewSecret(KeyKind)
	if !IsSecret(token, JoinTokenKind) || IsSecret(token, KeyKind) || !IsSecret(key, KeyKind) || IsSecret("aa_x", KeyKind) {
		t.Fatal("a secret of one kind is taken for the other")
	}
}

func TestJoinTokenUsable(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	past, future := now.Add(-time.Minute), now.Add(time.Minute)
	for _, c := range []struct {
		name string
		tok  JoinToken
		ok   bool
	}{
		{"open", JoinToken{}, true},
		{"not yet expired", JoinToken{ExpiresAt: &future}, true},
		{"expired", JoinToken{ExpiresAt: &past}, false},
		{"revoked", JoinToken{RevokedAt: &past}, false},
	} {
		if err := c.tok.Usable(now); (err == nil) != c.ok {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

func TestLabelsAreValidatedLikeKubernetesLabels(t *testing.T) {
	if _, err := ParseLabels([]string{"region=eu", "gpu=true", "tier=a.b-c_d"}); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"noequals", "=v", "k=", "agentarea.io/x=1", "k=v w", strings.Repeat("k", 64) + "=v"} {
		if _, err := ParseLabels([]string{bad}); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if _, err := ParseLabels([]string{"a=1", "a=2"}); err == nil {
		t.Error("a repeated key accepted")
	}
}

func TestSelectorMatchesEveryLabelItNames(t *testing.T) {
	labels := map[string]string{"region": "eu", "gpu": "true"}
	if !(Selector{}).Matches(labels) || !(Selector{"region": "eu"}).Matches(labels) {
		t.Fatal("a selector the labels satisfy refused them")
	}
	if (Selector{"region": "us"}).Matches(labels) || (Selector{"region": "eu", "disk": "ssd"}).Matches(labels) {
		t.Fatal("a selector the labels do not satisfy matched")
	}
}

func TestSettingsValidate(t *testing.T) {
	if err := (Settings{Execution: ExecutionPlatform}).Validate(); err != nil {
		t.Fatal(err)
	}
	if err := (Settings{Execution: ExecutionDataplanes, Selector: Selector{"region": "eu"}}).Validate(); err != nil {
		t.Fatal(err)
	}
	if err := (Settings{Execution: "elsewhere"}).Validate(); err == nil {
		t.Fatal("an unknown execution accepted")
	}
	if err := (Settings{Execution: ExecutionPlatform, Selector: Selector{"region": "eu"}}).Validate(); err == nil {
		t.Fatal("a selector on the platform accepted")
	}
}

func TestInternalHostRoundTrips(t *testing.T) {
	id := "6f1b0c1e-8a7b-4c55-9d43-2a3c1a0b9e11"
	host := InternalHost(id)
	got, ok := MachineOfHost(host)
	if !ok || got != id {
		t.Fatalf("%q -> %q %v", host, got, ok)
	}
	got, ok = MachineOfHost(host + ":80")
	if !ok || got != id {
		t.Fatalf("with port: %q %v", got, ok)
	}
	for _, other := range []string{"example.com", "x." + InternalSuffix, "evil.com/" + host, "a.b." + InternalSuffix} {
		if _, ok := MachineOfHost(other); ok {
			t.Errorf("%q taken for a machine", other)
		}
	}
}

func TestLeastLoadedPicksTheFewestThenTheFirst(t *testing.T) {
	ids := []string{"a", "b", "c"}
	if got := LeastLoaded(ids, map[string]int64{"a": 2, "b": 1, "c": 1}); got != "b" {
		t.Fatalf("got %q", got)
	}
	if got := LeastLoaded(ids, map[string]int64{"a": 2, "b": 3}); got != "c" {
		t.Fatalf("an idle machine is not chosen: %q", got)
	}
	if got := LeastLoaded(nil, nil); got != "" {
		t.Fatalf("no machine chose %q", got)
	}
}

func TestLeaseValueRoundTrips(t *testing.T) {
	v := LeaseValue("http://10.0.0.7:8000", "conn-1")
	holder, conn, ok := ParseLease(v)
	if !ok || holder != "http://10.0.0.7:8000" || conn != "conn-1" {
		t.Fatalf("%q -> %q %q %v", v, holder, conn, ok)
	}
	if _, _, ok := ParseLease("garbage"); ok {
		t.Fatal("garbage parsed")
	}
}
