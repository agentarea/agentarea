package app

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeOAuth is the API's OAuth surface and the two routes a machine's sign-in calls.
type fakeOAuth struct {
	srv        *httptest.Server
	mu         sync.Mutex
	challenge  string
	workspaces []string
	minted     map[string]any
	mintedIn   string
	bearer     string
	revoked    []string
}

func newFakeOAuth(t *testing.T, workspaces ...string) *fakeOAuth {
	t.Helper()
	f := &fakeOAuth{workspaces: workspaces}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/oauth-authorization-server", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"issuer": f.srv.URL, "authorization_endpoint": f.srv.URL + "/oauth2/auth",
			"token_endpoint": f.srv.URL + "/oauth2/token", "revocation_endpoint": f.srv.URL + "/oauth2/revoke",
			"code_challenge_methods_supported": []string{"S256"}})
	})
	mux.HandleFunc("GET /oauth2/auth", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("client_id") != cliClientID || q.Get("scope") != cliOAuthScope || q.Get("code_challenge_method") != "S256" ||
			q.Get("audience") != f.srv.URL || !strings.HasPrefix(q.Get("redirect_uri"), "http://127.0.0.1:") {
			http.Error(w, "bad authorize "+r.URL.RawQuery, http.StatusBadRequest)
			return
		}
		f.mu.Lock()
		f.challenge = q.Get("code_challenge")
		f.mu.Unlock()
		http.Redirect(w, r, q.Get("redirect_uri")+"?code=the-code&state="+url.QueryEscape(q.Get("state")), http.StatusFound)
	})
	mux.HandleFunc("POST /oauth2/token", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
		f.mu.Lock()
		ok := base64.RawURLEncoding.EncodeToString(sum[:]) == f.challenge
		f.mu.Unlock()
		if r.PostForm.Get("code") != "the-code" || r.PostForm.Get("client_id") != cliClientID || !ok {
			http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "user-token", "token_type": "bearer"})
	})
	mux.HandleFunc("POST /oauth2/revoke", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil || r.PostForm.Get("client_id") != cliClientID || r.PostForm.Get("token_type_hint") != "access_token" {
			http.Error(w, `{"error":"invalid_request"}`, http.StatusBadRequest)
			return
		}
		f.mu.Lock()
		f.revoked = append(f.revoked, r.PostForm.Get("token"))
		f.mu.Unlock()
	})
	mux.HandleFunc("GET /v1/workspaces", func(w http.ResponseWriter, r *http.Request) {
		out := []map[string]string{}
		for _, s := range f.workspaces {
			out = append(out, map[string]string{"slug": s})
		}
		_ = json.NewEncoder(w).Encode(out)
	})
	mux.HandleFunc("POST /v1/workspaces/{slug}/dataplanes/join-tokens", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.mu.Lock()
		f.minted, f.mintedIn, f.bearer = body, r.PathValue("slug"), r.Header.Get("Authorization")
		f.mu.Unlock()
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"token": "aadpj_joined"})
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

// browser follows the authorize URL to the loopback callback, as a person's browser would.
func browser(t *testing.T) func(string) error {
	return func(u string) error {
		go func() {
			res, err := http.Get(u) //nolint:noctx // a browser's navigation
			if err != nil {
				t.Errorf("browser: %v", err)
				return
			}
			_ = res.Body.Close()
		}()
		return nil
	}
}

func (f *fakeOAuth) login(t *testing.T, workspace string, open func(string) error) machineLogin {
	t.Helper()
	api, err := url.Parse(f.srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return machineLogin{API: api, Workspace: workspace, Name: "mac", HTTP: &http.Client{Timeout: 5 * time.Second}, Ports: []int{0}, Open: open}
}

func TestMachineLoginMintsASingleUseJoinTokenInTheOnlyWorkspace(t *testing.T) {
	f := newFakeOAuth(t, "acme")
	token, err := f.login(t, "", browser(t)).joinToken(context.Background())
	if err != nil || token != "aadpj_joined" {
		t.Fatalf("%q %v", token, err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	expires, _ := time.Parse(time.RFC3339, f.minted["expires_at"].(string))
	if f.mintedIn != "acme" || f.bearer != "Bearer user-token" || f.minted["max_uses"] != 1.0 || f.minted["name"] != "machine mac" ||
		time.Until(expires) > loginJoinExpiry || time.Until(expires) < loginJoinExpiry-time.Minute {
		t.Fatalf("minted %v in %s with %s", f.minted, f.mintedIn, f.bearer)
	}
	if len(f.revoked) != 1 || f.revoked[0] != "user-token" {
		t.Fatalf("the person's token outlived the mint: revoked %v", f.revoked)
	}
	if strings.Contains(cliOAuthScope, "offline_access") {
		t.Fatalf("a machine's sign-in asks for a refresh token: %s", cliOAuthScope)
	}
}

func TestMachineLoginNeedsAWorkspaceWhenThePersonHasSeveral(t *testing.T) {
	f := newFakeOAuth(t, "acme", "beta")
	if _, err := f.login(t, "", browser(t)).joinToken(context.Background()); !errors.Is(err, ErrUsage) || !strings.Contains(err.Error(), "acme, beta") {
		t.Fatalf("%v", err)
	}
	token, err := f.login(t, "beta", browser(t)).joinToken(context.Background())
	f.mu.Lock()
	defer f.mu.Unlock()
	if err != nil || token != "aadpj_joined" || f.mintedIn != "beta" {
		t.Fatalf("%q %v %s", token, err, f.mintedIn)
	}
}

func TestMachineLoginRefusesAForgedCallback(t *testing.T) {
	f := newFakeOAuth(t, "acme")
	forged := func(u string) error {
		parsed, err := url.Parse(u)
		if err != nil {
			return err
		}
		go func() {
			res, err := http.Get(parsed.Query().Get("redirect_uri") + "?code=stolen&state=other") //nolint:noctx // a forged navigation
			if err == nil {
				_ = res.Body.Close()
			}
		}()
		return nil
	}
	if _, err := f.login(t, "", forged).joinToken(context.Background()); err == nil || !strings.Contains(err.Error(), "state does not match") {
		t.Fatalf("%v", err)
	}
}

func TestMachineLoginRefusesAServerWithoutPKCE(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"issuer": "x", "authorization_endpoint": "http://x/a", "token_endpoint": "http://x/t", "revocation_endpoint": "http://x/r"})
	}))
	defer srv.Close()
	api, _ := url.Parse(srv.URL)
	l := machineLogin{API: api, HTTP: srv.Client(), Ports: []int{0}, Open: func(string) error { t.Fatal("opened a browser"); return nil }}
	if _, err := l.joinToken(context.Background()); err == nil || !strings.Contains(err.Error(), "S256") {
		t.Fatalf("%v", err)
	}
}
