package service

import (
	"net/url"
	"testing"
)

func TestAuthorizeURLAsksWhichAccount(t *testing.T) {
	cases := []struct {
		name     string
		endpoint string
		declared map[string]string
		want     map[string]string
		absent   []string
	}{
		{"yandex ru", "https://oauth.yandex.ru/authorize", nil, map[string]string{"force_confirm": "yes"}, []string{"prompt"}},
		{"yandex com", "https://OAuth.Yandex.com/authorize", nil, map[string]string{"force_confirm": "yes"}, []string{"prompt"}},
		{"google", "https://accounts.google.com/o/oauth2/v2/auth", nil,
			map[string]string{"prompt": "select_account consent"}, []string{"force_confirm"}},
		// The catalog's Google provider declares prompt=consent and offline access.
		{"google declared", "https://accounts.google.com/o/oauth2/v2/auth",
			map[string]string{"prompt": "consent", "access_type": "offline"},
			map[string]string{"prompt": "select_account consent", "access_type": "offline"}, nil},
		{"google declared none", "https://accounts.google.com/o/oauth2/v2/auth",
			map[string]string{"prompt": "none"}, map[string]string{"prompt": "none"}, nil},
		{"yandex declared", "https://oauth.yandex.ru/authorize",
			map[string]string{"force_confirm": "no"}, map[string]string{"force_confirm": "no"}, nil},
		{"unknown host", "https://auth.example.com/authorize", nil, nil, []string{"prompt", "force_confirm"}},
		{"unknown host declared", "https://auth.example.com/authorize",
			map[string]string{"prompt": "login"}, map[string]string{"prompt": "login"}, []string{"force_confirm"}},
	}
	for _, c := range cases {
		p := oauthProfile{AuthorizationEndpoint: c.endpoint, AuthorizeParams: c.declared}
		u, err := url.Parse(oaAuthorizeURL(p, "cid", "https://app.example/cb", "chal", "st", []string{"read"}))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		q := u.Query()
		for k, v := range c.want {
			if q.Get(k) != v {
				t.Errorf("%s: %s = %q, want %q (%s)", c.name, k, q.Get(k), v, u)
			}
		}
		for _, k := range c.absent {
			if q.Has(k) {
				t.Errorf("%s: %s present (%s)", c.name, k, u)
			}
		}
		if q.Get("client_id") != "cid" || q.Get("state") != "st" || q.Get("scope") != "read" {
			t.Errorf("%s: protocol params %s", c.name, u)
		}
	}
	// An unknown host's URL is exactly what it was before account choice.
	p := oauthProfile{AuthorizationEndpoint: "https://auth.example.com/authorize"}
	want := "https://auth.example.com/authorize?response_type=code&client_id=cid&redirect_uri=https%3A%2F%2Fapp.example%2Fcb" +
		"&state=st&code_challenge=chal&code_challenge_method=S256&scope=read"
	if got := oaAuthorizeURL(p, "cid", "https://app.example/cb", "chal", "st", []string{"read"}); got != want {
		t.Fatalf("unknown host = %s, want %s", got, want)
	}
}
