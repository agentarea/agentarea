package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
)

func (a *oaAuth) List(context.Context, db.Session) ([]domain.AuthConfig, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]domain.AuthConfig, 0, len(a.rows))
	for _, r := range a.rows {
		out = append(out, r)
	}
	return out, nil
}

func idToken(t *testing.T, claims map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	return "eyJhbGciOiJSUzI1NiJ9." + base64.RawURLEncoding.EncodeToString(raw) + ".sig"
}

func TestIDTokenAccount(t *testing.T) {
	cases := []struct {
		token string
		want  string
	}{
		{idToken(t, map[string]any{"email": "ann@example.com", "preferred_username": "ann"}), "ann@example.com"},
		{idToken(t, map[string]any{"email": " ", "preferred_username": "ann"}), "ann"},
		{idToken(t, map[string]any{"sub": "1"}), ""},
		{idToken(t, map[string]any{"email": 42}), ""},
		{"not-a-jwt", ""},
		{"a.!!!.c", ""},
		{"", ""},
	}
	for _, c := range cases {
		if got := oaIDTokenAccount(c.token); got != c.want {
			t.Errorf("%q = %q, want %q", c.token, got, c.want)
		}
	}
}

func TestSignedInConfig(t *testing.T) {
	cur := map[string]any{"token_url": "https://t", "account": "old@example.com"}
	if _, changed := signedInConfig(cur, nil, "old@example.com"); changed {
		t.Fatal("the same account and no scopes wrote the config")
	}
	if _, changed := signedInConfig(map[string]any{}, nil, ""); changed {
		t.Fatal("no account and no scopes wrote the config")
	}
	got, changed := signedInConfig(cur, []string{"read"}, "new@example.com")
	want := map[string]any{"token_url": "https://t", "account": "new@example.com", "scopes": []string{"read"}}
	if !changed || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v %v", got, changed)
	}
	// Another account not read: the one before it is cleared, not kept.
	got, changed = signedInConfig(cur, nil, "")
	if !changed || !reflect.DeepEqual(got, map[string]any{"token_url": "https://t"}) {
		t.Fatalf("got %v %v", got, changed)
	}
	if cur["account"] != "old@example.com" {
		t.Fatalf("the current config was changed: %v", cur)
	}
}

// signIn runs one sign-in of conn to its end, the token endpoint answering answer.
func signIn(t *testing.T, f *oauthFixture, p *oauthProvider, conn uuid.UUID, answer map[string]any) uuid.UUID {
	t.Helper()
	p.token = func(url.Values, *http.Request) (int, map[string]any) { return 200, answer }
	ctx := context.Background()
	cid, sec := "cid", "csec"
	loc, _, err := f.svc.OAuthAuthorize(ctx, f.caller, AuthorizeRequest{
		Target: OAuthTarget{OpenAPIConnectionID: &conn}, Mode: "custom",
		Custom: CustomOAuthApp{ClientID: &cid, ClientSecret: &sec},
	})
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(loc)
	back, err := f.svc.OAuthReceive(ctx, u.Query().Get("state"), "code-1", "", "")
	if err != nil {
		t.Fatal(err)
	}
	enter := func(context.Context, string) (authn.Caller, error) { return f.caller, nil }
	done, err := f.svc.OAuthFinish(ctx, f.caller.Principal, strings.TrimPrefix(back, "https://app.example/oauth/finish?token="), enter)
	if err != nil || !strings.HasSuffix(done, "oauth=success") {
		t.Fatalf("finish %q %v", done, err)
	}
	return f.store.attached[conn]
}

func TestFinishRecordsTheAccountSignedInAs(t *testing.T) {
	p := newOAuthProvider(t)
	f := newOAuthFixture(t, p, Config{})
	item, conn := uuid.New(), uuid.New()
	itemID := item.String()
	f.items[item] = CatalogAPIItem{ID: item, Name: "Acme", Spec: map[string]any{
		"base_url": p.srv.URL + "/api",
		"oauth": map[string]any{"provider_key": "acme", "authorization_url": p.srv.URL + "/authorize",
			"token_url": p.srv.URL + "/token", "scopes": []any{"openid", "email"}},
	}}
	f.conns.rows[conn] = domain.Connection{ID: conn.String(), RegistryItemID: &itemID}

	authID := signIn(t, f, p, conn, map[string]any{
		"access_token": "at", "id_token": idToken(t, map[string]any{"email": "ann@example.com"}),
	})
	if got := AccountOf(f.auth.rows[authID]); got != "ann@example.com" {
		t.Fatalf("account %q, config %v", got, f.auth.rows[authID].Config)
	}
	// /connections shows it on the connection the config signs in.
	authIDStr := authID.String()
	items := []Item{
		{Kind: "openapi", API: &ConnectionView{Connection: domain.Connection{ID: conn.String(), AuthConfigID: &authIDStr}}},
		{Kind: "openapi", API: &ConnectionView{Connection: domain.Connection{ID: uuid.NewString()}}},
	}
	if err := f.svc.withAccounts(context.Background(), f.caller, items); err != nil {
		t.Fatal(err)
	}
	if items[0].Account != "ann@example.com" || items[1].Account != "" {
		t.Fatalf("accounts %q %q", items[0].Account, items[1].Account)
	}

	// A sign-in whose account is not read never keeps the one before it.
	authID = signIn(t, f, p, conn, map[string]any{"access_token": "at2"})
	if got := AccountOf(f.auth.rows[authID]); got != "" {
		t.Fatalf("account %q after a sign-in that read none", got)
	}
}

// toServer sends every request to srv, whatever host it names.
type toServer struct{ srv *httptest.Server }

func (r toServer) RoundTrip(req *http.Request) (*http.Response, error) {
	u, _ := url.Parse(r.srv.URL)
	out := req.Clone(req.Context())
	out.URL.Scheme, out.URL.Host, out.Host = u.Scheme, u.Host, req.URL.Host
	return r.srv.Client().Transport.RoundTrip(out)
}

func TestYandexAccountIsAskedOfItsAccountEndpoint(t *testing.T) {
	var answer map[string]any
	status := http.StatusOK
	var seen *http.Request
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(answer)
	}))
	t.Cleanup(srv.Close)
	f := newOAuthFixture(t, nil, Config{})
	f.svc.d.Out = oaOut{toServer{srv}}
	ctx := context.Background()
	yandex := domain.AuthConfig{ID: "a1", Config: map[string]any{"token_url": "https://oauth.yandex.ru/token"}}

	answer = map[string]any{"login": "ann", "default_email": "ann@yandex.ru", "id": "1"}
	if got := f.svc.upstreamAccount(ctx, yandex, map[string]any{"access_token": "yt"}); got != "ann@yandex.ru" {
		t.Fatalf("account %q", got)
	}
	if seen.Host != "login.yandex.ru" || seen.URL.Path != "/info" || seen.URL.Query().Get("format") != "json" ||
		seen.Header.Get("Authorization") != "OAuth yt" {
		t.Fatalf("request %s %s %v", seen.Host, seen.URL, seen.Header)
	}
	// A token without the email right: Yandex still answers the login.
	answer = map[string]any{"login": "ann", "id": "1"}
	if got := f.svc.upstreamAccount(ctx, yandex, map[string]any{"access_token": "yt"}); got != "ann" {
		t.Fatalf("account %q", got)
	}
	// A failure leaves it empty; the sign-in goes on.
	status = http.StatusUnauthorized
	if got := f.svc.upstreamAccount(ctx, yandex, map[string]any{"access_token": "yt"}); got != "" {
		t.Fatalf("account %q from a refused read", got)
	}
	// A host without an account endpoint is never asked.
	seen = nil
	other := domain.AuthConfig{ID: "a2", Config: map[string]any{"token_url": "https://auth.example.com/token"}}
	if got := f.svc.upstreamAccount(ctx, other, map[string]any{"access_token": "t"}); got != "" || seen != nil {
		t.Fatalf("account %q, asked %v", got, seen)
	}
	// An id_token answers first, without a request.
	status = http.StatusOK
	got := f.svc.upstreamAccount(ctx, yandex, map[string]any{
		"access_token": "yt", "id_token": idToken(t, map[string]any{"email": "id@example.com"}),
	})
	if got != "id@example.com" || seen != nil {
		t.Fatalf("account %q, asked %v", got, seen)
	}
}
