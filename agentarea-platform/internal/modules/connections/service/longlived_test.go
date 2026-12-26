package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
)

// attachedAuth keeps on the connection the auth config the real store writes there.
type attachedAuth struct {
	*oaOAuthStore
	conns *writesStore
	fail  error
}

func (s attachedAuth) AttachConnectionAuth(ctx context.Context, sess db.Session, conn, auth uuid.UUID, now time.Time) (string, error) {
	if s.fail != nil {
		return "", s.fail
	}
	c, ok := s.conns.rows[conn]
	if !ok {
		return "", nil
	}
	id := auth.String()
	c.AuthConfigID, c.Status = &id, "active"
	s.conns.rows[conn] = c
	return s.oaOAuthStore.AttachConnectionAuth(ctx, sess, conn, auth, now)
}

// photos is a service of the Instagram kind: a code gives a one-hour token in a
// "data" list, the hour's token a sixty-day one, and that one renews itself.
type photos struct {
	srv     *httptest.Server
	posted  []string
	renewed int
	down    bool
}

const photosTokenLife = 60 * 24 * 3600

func newPhotos(t *testing.T) *photos {
	t.Helper()
	p := &photos{}
	mux := http.NewServeMux()
	answer := func(w http.ResponseWriter, ok bool, token string) {
		if !ok {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": token, "token_type": "bearer", "expires_in": photosTokenLife})
	}
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.PostForm.Get("client_id") != "cid" || r.PostForm.Get("client_secret") != "sec" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"access_token": "hour-" + r.PostForm.Get("code"), "user_id": "1"}}})
	})
	mux.HandleFunc("GET /long", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		who, short := strings.CutPrefix(q.Get("access_token"), "hour-")
		answer(w, short && q.Get("grant_type") == "ig_exchange_token" && q.Get("client_secret") == "sec", "long-"+who)
	})
	mux.HandleFunc("GET /renew", func(w http.ResponseWriter, r *http.Request) {
		if p.down {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		who, long := strings.CutPrefix(r.URL.Query().Get("access_token"), "long-")
		p.renewed++
		answer(w, long && r.URL.Query().Get("grant_type") == "ig_refresh_token", "long-"+who+"+")
	})
	mux.HandleFunc("POST /videos", func(w http.ResponseWriter, r *http.Request) {
		p.posted = append(p.posted, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		_, _ = w.Write([]byte(`{}`))
	})
	p.srv = httptest.NewTLSServer(mux)
	t.Cleanup(p.srv.Close)
	return p
}

func (p *photos) item() CatalogAPIItem {
	return CatalogAPIItem{ID: uuid.New(), Name: "Photos", Spec: map[string]any{
		"base_url": p.srv.URL,
		"spec_content": map[string]any{"openapi": "3.0.0", "info": map[string]any{"title": "P", "version": "1"},
			"paths": map[string]any{"/videos": map[string]any{"post": map[string]any{"operationId": "videos_insert"}}}},
		"oauth": map[string]any{"provider_key": "photos", "authorization_url": p.srv.URL + "/authorize", "token_url": p.srv.URL + "/token",
			"scopes": []any{"basic"}, "allowed_api_origins": []any{p.srv.URL},
			"long_lived_token": map[string]any{"exchange_url": p.srv.URL + "/long", "exchange_grant_type": "ig_exchange_token",
				"refresh_url": p.srv.URL + "/renew", "refresh_grant_type": "ig_refresh_token"}},
	}}
}

func newPhotosFixture(t *testing.T) (*accountFixture, *photos, CatalogAPIItem) {
	t.Helper()
	f := newAccountFixture(t)
	p := newPhotos(t)
	d := f.svc.d
	conns := f.accounts.conns
	conns.workspace = f.caller.Workspace.ID()
	out := d.Out.(accountOut)
	d.Out = accountOut{p.srv.Client().Transport, out.guard}
	d.OAuthStore = attachedAuth{oaOAuthStore: f.store, conns: conns}
	d.Instances = listedInstances{}
	f.svc = New(d)
	it := p.item()
	f.items[it.ID] = it
	return f, p, it
}

func ownApp(id, secret string) CustomOAuthApp {
	return CustomOAuthApp{ClientID: &id, ClientSecret: &secret}
}

func TestAConnectionIsReadyForCustomersWithNobodySignedIn(t *testing.T) {
	f, p, it := newPhotosFixture(t)
	v, err := f.svc.ConnectCatalogForCustomers(context.Background(), f.caller, it.ID, ownApp("cid", "sec"))
	if err != nil {
		t.Fatal(err)
	}
	if v.Connection.Accounts != domain.AccountsEndUser || v.Connection.Status != "active" || v.Connection.AuthConfigID == nil {
		t.Fatalf("connection %+v", v.Connection)
	}
	stored := f.stored(t, uuid.MustParse(*v.Connection.AuthConfigID))
	if stored["client_secret"] != "sec" || oaPyStr(stored["access_token"]) != "" { // pragma: allowlist secret
		t.Fatalf("the connection's own credentials: %v", stored)
	}
	f.conn = uuid.MustParse(v.Connection.ID)
	f.connect(t, "anna", "anna")
	f.connect(t, "boris", "boris")
	for _, who := range []string{"anna", "boris"} {
		if r := f.post(who); !r.Success {
			t.Fatalf("%s: %+v", who, r)
		}
	}
	if want := []string{"long-anna", "long-boris"}; !slices.Equal(p.posted, want) || p.renewed != 0 {
		t.Fatalf("posted as %v, want %v; renewed %d times", p.posted, want, p.renewed)
	}
}

func TestALongLivedTokenIsRenewedBeforeItsEnd(t *testing.T) {
	f, p, it := newPhotosFixture(t)
	v, err := f.svc.ConnectCatalogForCustomers(context.Background(), f.caller, it.ID, ownApp("cid", "sec"))
	if err != nil {
		t.Fatal(err)
	}
	f.conn = uuid.MustParse(v.Connection.ID)
	f.connect(t, "anna", "anna")
	step := func(days int, down bool, want string, renewed int) {
		t.Helper()
		f.now = f.now.Add(time.Duration(days) * 24 * time.Hour)
		p.down, p.posted = down, nil
		if r := f.post("anna"); !r.Success {
			t.Fatalf("%+v", r)
		}
		if !slices.Equal(p.posted, []string{want}) || p.renewed != renewed {
			t.Fatalf("posted as %v, want %s; renewed %d times, want %d", p.posted, want, p.renewed, renewed)
		}
	}
	step(29, false, "long-anna", 0)
	step(3, true, "long-anna", 0)
	step(0, false, "long-anna", 0) // a failed renewal is not tried again at once
	step(1, false, "long-anna+", 1)
	step(1, false, "long-anna+", 1)

	f.now = f.now.Add(61 * 24 * time.Hour)
	p.down = false
	p.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadRequest) })
	if r := f.post("anna"); r.Success || !strings.HasPrefix(r.Error, domain.AccountCodeReauth) {
		t.Fatalf("an account whose token ended: %+v", r)
	}
}

func TestConnectForCustomersRefusals(t *testing.T) {
	f, p, it := newPhotosFixture(t)
	var refused *OAuthError
	if _, err := f.svc.ConnectCatalogForCustomers(context.Background(), f.caller, it.ID, CustomOAuthApp{}); !errors.As(err, &refused) || refused.Code != "oauth_app_required" {
		t.Fatalf("no OAuth app anywhere: %v", err)
	}
	elsewhere := p.item()
	oauth := elsewhere.Spec["oauth"].(map[string]any)
	oauth["long_lived_token"].(map[string]any)["exchange_url"] = "https://elsewhere.test/long"
	half := p.item()
	delete(half.Spec["oauth"].(map[string]any)["long_lived_token"].(map[string]any), "refresh_url")
	keyed := p.item()
	delete(keyed.Spec, "oauth")
	keyed.Spec["api_key"] = map[string]any{"fields": []any{map[string]any{"name": "X-Key", "label": "Key", "location": "header"}}}
	for name, bad := range map[string]CatalogAPIItem{"long-lived exchange elsewhere": elsewhere, "half a long-lived exchange": half, "a key": keyed} {
		f.items[bad.ID] = bad
		if v, err := f.svc.ConnectCatalogForCustomers(context.Background(), f.caller, bad.ID, ownApp("cid", "sec")); err == nil {
			t.Errorf("%s: connected %+v", name, v.Connection)
		}
	}
	broken := errors.New("write failed")
	f.svc.d.OAuthStore = attachedAuth{oaOAuthStore: f.store, conns: f.accounts.conns, fail: broken}
	if _, err := f.svc.ConnectCatalogForCustomers(context.Background(), f.caller, it.ID, ownApp("cid", "sec")); !errors.Is(err, broken) {
		t.Fatalf("a failed write: %v", err)
	}
	if n := len(f.accounts.conns.rows); n != 1 {
		t.Fatalf("%d connections after refusals, want the fixture's one", n)
	}
}

func TestAPlatformAppsSecretStaysWithItsOrigins(t *testing.T) {
	f, p, _ := newPhotosFixture(t)
	app := OAuthApp{Issuer: "https://photos.test", ClientID: "cid", ClientSecret: "sec", TokenEndpoint: p.srv.URL + "/token", ResourceOrigins: []string{"https://other.test"}}
	f.svc.d.Config.OAuthApps = []OAuthApp{app}
	a := domain.AuthConfig{ID: uuid.NewString(), Config: map[string]any{"credential_mode": domain.CredentialModeManaged, "platform_oauth_issuer": app.Issuer}}
	l := &longLivedToken{ExchangeURL: p.srv.URL + "/long", ExchangeGrant: "ig_exchange_token", RefreshURL: p.srv.URL + "/renew", RefreshGrant: "ig_refresh_token"}
	if _, err := f.svc.exchangeForLongLived(context.Background(), a, l, "hour-x", "sec"); err == nil {
		t.Fatal("the platform app's secret was sent outside its origins")
	}
	f.svc.d.Config.OAuthApps[0].ResourceOrigins = []string{p.srv.URL}
	got, err := f.svc.exchangeForLongLived(context.Background(), a, l, "hour-x", "sec")
	if err != nil || got["access_token"] != "long-x" {
		t.Fatalf("%v %v", got, err)
	}
	p.srv.Close()
	if _, _, err := f.svc.renewLongLived(context.Background(), a, l, "long-x"); err == nil || strings.Contains(err.Error(), url.QueryEscape("long-x")) {
		t.Fatalf("an error must not quote the token: %v", err)
	}
}
