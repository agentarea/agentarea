package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The person signs a machine in as the first-party CLI client: a public client with loopback
// redirects on these ports, granted the whole account (agentarea-cli/source/services/oauth.ts).
// The machine asks for no refresh token, and revokes its access token once the join token is minted.
const (
	cliClientID     = "agentarea-cli"
	cliOAuthScope   = "api openid"
	loginTimeout    = 5 * time.Minute
	loginJoinExpiry = 10 * time.Minute
)

func loginCallbackPorts() []int { return []int{51789, 51790, 51791} }

// machineLogin is how `agentarea dataplane --login` reaches the person and the API.
type machineLogin struct {
	API *url.URL
	// Workspace is the slug of the workspace to join; empty: the person's only one.
	Workspace string
	// Personal: the machine is the person's own.
	Personal bool
	// Name names the join token after the machine.
	Name  string
	HTTP  *http.Client
	Ports []int
	// Open shows the person the sign-in page.
	Open func(authorizeURL string) error
}

type authServer struct {
	Issuer                string   `json:"issuer"`
	AuthorizationEndpoint string   `json:"authorization_endpoint"`
	TokenEndpoint         string   `json:"token_endpoint"`
	RevocationEndpoint    string   `json:"revocation_endpoint"`
	ChallengeMethods      []string `json:"code_challenge_methods_supported"`
}

// joinToken signs the person in through their browser (authorization code with PKCE on a
// loopback redirect), mints a join token that admits this one machine for a few minutes in
// the workspace, and returns it. The person's token is used for that one call, kept nowhere, and
// revoked after it.
func (l machineLogin) joinToken(ctx context.Context) (string, error) {
	meta, err := l.discover(ctx)
	if err != nil {
		return "", err
	}
	ln, port, err := listenLoopback(l.Ports)
	if err != nil {
		return "", err
	}
	defer func() { _ = ln.Close() }()
	verifier, challenge, err := pkcePair()
	if err != nil {
		return "", err
	}
	state, err := randomURLSafe(16)
	if err != nil {
		return "", err
	}
	redirect := "http://127.0.0.1:" + strconv.Itoa(port) + "/callback"
	codes := make(chan string, 1)
	failures := make(chan error, 1)
	srv := &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/callback" {
			http.NotFound(w, r)
			return
		}
		code, err := callbackCode(r.URL.Query(), state)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			select {
			case failures <- err:
			default:
			}
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, `<!doctype html><meta charset="utf-8"><title>AgentArea</title><body style="font-family:system-ui;padding:3rem"><h2>This machine is joining AgentArea</h2><p>You can close this tab and return to the terminal.</p>`)
		select {
		case codes <- code:
		default:
		}
	})}
	go func() { _ = srv.Serve(ln) }()
	defer func() { _ = srv.Close() }()
	authorize, err := url.Parse(meta.AuthorizationEndpoint)
	if err != nil {
		return "", fmt.Errorf("authorization endpoint %q: %w", meta.AuthorizationEndpoint, err)
	}
	q := authorize.Query()
	for k, v := range map[string]string{
		"response_type": "code", "client_id": cliClientID, "redirect_uri": redirect, "scope": cliOAuthScope, "state": state,
		"code_challenge": challenge, "code_challenge_method": "S256", "audience": strings.TrimRight(l.API.String(), "/"),
	} {
		q.Set(k, v)
	}
	authorize.RawQuery = q.Encode()
	if err := l.Open(authorize.String()); err != nil {
		return "", err
	}
	wait, cancel := context.WithTimeout(ctx, loginTimeout)
	defer cancel()
	var code string
	select {
	case code = <-codes:
	case err := <-failures:
		return "", err
	case <-wait.Done():
		return "", errors.New("timed out waiting for the browser sign-in")
	}
	access, err := l.exchange(ctx, meta, code, redirect, verifier)
	if err != nil {
		return "", err
	}
	token, err := l.mintIn(ctx, access)
	if rerr := l.revoke(context.WithoutCancel(ctx), meta, access); rerr != nil {
		return "", errors.Join(err, rerr)
	}
	return token, err
}

func (l machineLogin) mintIn(ctx context.Context, access string) (string, error) {
	slug, err := l.workspace(ctx, access)
	if err != nil {
		return "", err
	}
	return l.mint(ctx, access, slug)
}

// revoke ends the person's access token (RFC 7009).
func (l machineLogin) revoke(ctx context.Context, meta authServer, access string) error {
	form := url.Values{"token": {access}, "token_type_hint": {"access_token"}, "client_id": {cliClientID}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, meta.RevocationEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := l.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("revoke the sign-in's access token: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode/100 != 2 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("revoke the sign-in's access token: %s answered %d: %s", meta.RevocationEndpoint, resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return nil
}

func (l machineLogin) discover(ctx context.Context) (authServer, error) {
	var meta authServer
	target := l.API.JoinPath("/.well-known/oauth-authorization-server").String()
	if err := l.call(ctx, http.MethodGet, target, "", nil, &meta); err != nil {
		return authServer{}, fmt.Errorf("OAuth discovery: %w", err)
	}
	if meta.AuthorizationEndpoint == "" || meta.TokenEndpoint == "" || meta.RevocationEndpoint == "" {
		return authServer{}, fmt.Errorf("OAuth discovery at %s names no authorization, token or revocation endpoint", target)
	}
	if !slices.Contains(meta.ChallengeMethods, "S256") {
		return authServer{}, fmt.Errorf("authorization server %s does not offer PKCE S256", meta.Issuer)
	}
	return meta, nil
}

func (l machineLogin) exchange(ctx context.Context, meta authServer, code, redirect, verifier string) (string, error) {
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {redirect},
		"client_id": {cliClientID}, "code_verifier": {verifier}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, meta.TokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	if err := l.do(req, &tok); err != nil {
		return "", fmt.Errorf("token request: %w", err)
	}
	if tok.AccessToken == "" {
		return "", errors.New("the token endpoint returned no access token")
	}
	return tok.AccessToken, nil
}

func (l machineLogin) workspace(ctx context.Context, access string) (string, error) {
	if l.Workspace != "" {
		return l.Workspace, nil
	}
	var all []struct {
		Slug string `json:"slug"`
	}
	if err := l.call(ctx, http.MethodGet, l.API.JoinPath("/v1/workspaces").String(), access, nil, &all); err != nil {
		return "", fmt.Errorf("list your workspaces: %w", err)
	}
	if len(all) != 1 {
		slugs := make([]string, len(all))
		for i, w := range all {
			slugs[i] = w.Slug
		}
		return "", fmt.Errorf("%w: you are in %d workspaces (%s); name the one to join with --workspace", ErrUsage, len(all), strings.Join(slugs, ", "))
	}
	return all[0].Slug, nil
}

func (l machineLogin) mint(ctx context.Context, access, slug string) (string, error) {
	body := map[string]any{"name": "machine " + l.Name, "max_uses": 1, "expires_at": time.Now().UTC().Add(loginJoinExpiry).Format(time.RFC3339)}
	if l.Personal {
		body["personal"] = true
	}
	var created struct {
		Token string `json:"token"`
	}
	target := l.API.JoinPath("/v1/workspaces", slug, "dataplanes", "join-tokens").String()
	if err := l.call(ctx, http.MethodPost, target, access, body, &created); err != nil {
		return "", fmt.Errorf("create a join token in %s: %w", slug, err)
	}
	if created.Token == "" {
		return "", errors.New("the platform returned no join token")
	}
	return created.Token, nil
}

func (l machineLogin) call(ctx context.Context, method, target, access string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, rd)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if access != "" {
		req.Header.Set("Authorization", "Bearer "+access)
	}
	return l.do(req, out)
}

func (l machineLogin) do(req *http.Request, out any) error {
	resp, err := l.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("%s %s answered %d: %s", req.Method, req.URL.Redacted(), resp.StatusCode, strings.TrimSpace(string(b[:min(len(b), 512)])))
	}
	return json.Unmarshal(b, out)
}

func listenLoopback(ports []int) (net.Listener, int, error) {
	for _, p := range ports {
		ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(p)))
		if err == nil {
			return ln, ln.Addr().(*net.TCPAddr).Port, nil
		}
	}
	return nil, 0, fmt.Errorf("no free loopback port for the sign-in callback (tried %v); free one and retry", ports)
}

func callbackCode(q url.Values, state string) (string, error) {
	if e := q.Get("error"); e != "" {
		if d := q.Get("error_description"); d != "" {
			return "", fmt.Errorf("sign-in failed: %s: %s", e, d)
		}
		return "", fmt.Errorf("sign-in failed: %s", e)
	}
	if q.Get("state") != state {
		return "", errors.New("the sign-in callback's state does not match; discarding it")
	}
	code := q.Get("code")
	if code == "" {
		return "", errors.New("the sign-in callback carried no code")
	}
	return code, nil
}

func pkcePair() (verifier, challenge string, err error) {
	if verifier, err = randomURLSafe(32); err != nil {
		return "", "", err
	}
	sum := sha256.Sum256([]byte(verifier))
	return verifier, base64.RawURLEncoding.EncodeToString(sum[:]), nil
}

func randomURLSafe(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// openBrowser shows url in the person's browser; the URL is printed first for a machine without one.
func openBrowser(out io.Writer) func(string) error {
	return func(u string) error {
		if _, err := fmt.Fprintf(out, "Sign in to join this machine: %s\n", u); err != nil {
			return err
		}
		var cmd *exec.Cmd
		switch runtime.GOOS {
		case "darwin":
			cmd = exec.Command("open", u)
		case "linux":
			cmd = exec.Command("xdg-open", u)
		default:
			return nil
		}
		if err := cmd.Start(); err != nil {
			_, werr := fmt.Fprintln(out, "Could not open a browser; open the URL above.")
			return werr
		}
		return cmd.Process.Release()
	}
}
