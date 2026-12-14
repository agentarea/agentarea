package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/netguard"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
)

// accountConfigKey is the auth config field holding the upstream account a
// sign-in signed in as, so two connections to one provider tell apart.
const accountConfigKey = "account"

const accountTimeout = 5 * time.Second

// accountEndpoint is a token host's own "who is this" endpoint, for a
// provider that issues no id_token: Yandex answers its login to any token it
// issued, whatever its scopes, and its email with the email right.
func accountEndpoint(tokenHost string) string {
	switch tokenHost {
	case "oauth.yandex.ru", "oauth.yandex.com":
		return "https://login.yandex.ru/info?format=json"
	}
	return ""
}

// upstreamAccount is who the sign-in that answered token signed in as: the
// id_token's email or preferred_username, else what the token host's own
// account endpoint answers. Empty when neither says; failing to read it is
// logged and never fails the sign-in.
func (s *Service) upstreamAccount(ctx context.Context, a domain.AuthConfig, token map[string]any) string {
	if acct := oaIDTokenAccount(oaPyStr(token["id_token"])); acct != "" {
		return acct
	}
	endpoint, err := s.tokenEndpoint(a)
	if err != nil {
		return ""
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return ""
	}
	info := accountEndpoint(strings.ToLower(u.Hostname()))
	if info == "" {
		return ""
	}
	acct, err := s.fetchAccount(ctx, info, oaPyStr(token["access_token"]))
	if err != nil {
		s.d.Log.WarnContext(ctx, "OAuth account read failed", "auth_config_id", a.ID, "error", err)
	}
	return acct
}

// signedInConfig is an auth config after a sign-in: the scopes picked, when
// the flow picked them, and the account it signed in as, cleared when it was
// not read so a sign-in to another account never shows the one before it.
// changed is false when there is nothing to write.
func signedInConfig(cur map[string]any, scopes []string, account string) (map[string]any, bool) {
	held, _ := cur[accountConfigKey].(string)
	if scopes == nil && held == account {
		return cur, false
	}
	cfg := make(map[string]any, len(cur)+2)
	for k, v := range cur {
		cfg[k] = v
	}
	if scopes != nil {
		cfg["scopes"] = scopes
	}
	if account != "" {
		cfg[accountConfigKey] = account
	} else {
		delete(cfg, accountConfigKey)
	}
	return cfg, true
}

// AccountOf is the upstream account an auth config last signed in as, or "".
func AccountOf(a domain.AuthConfig) string {
	acct, _ := a.Config[accountConfigKey].(string)
	return acct
}

// oaIDTokenAccount is the email, else the preferred_username, of an id_token.
// The token came straight from the token endpoint over TLS, which OIDC Core
// §3.1.3.7 lets stand for its signature; the account is only shown.
func oaIDTokenAccount(idToken string) string {
	parts := strings.Split(idToken, ".")
	if len(parts) != 3 {
		return ""
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return ""
	}
	var claims map[string]any
	if json.Unmarshal(raw, &claims) != nil {
		return ""
	}
	return oaAccountOf(claims, "email", "preferred_username")
}

// oaAccountOf is the first of keys claims holds as a non-blank string.
func oaAccountOf(claims map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := claims[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// fetchAccount asks a provider's account endpoint who access is.
func (s *Service) fetchAccount(ctx context.Context, endpoint, access string) (string, error) {
	if access == "" {
		return "", errors.New("no access token")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", netguard.SafeURLError(err)
	}
	req.Header.Set("Authorization", "OAuth "+access)
	req.Header.Set("Accept", "application/json")
	resp, err := s.httpClient(netguard.Member, accountTimeout, false).Do(req)
	if err != nil {
		return "", netguard.SafeURLError(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("account endpoint answered %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxOAuthBody))
	if err != nil {
		return "", err
	}
	data, err := oaDecodeObject(body)
	if err != nil || data == nil {
		return "", errors.New("account endpoint answered no object")
	}
	return oaAccountOf(data, "default_email", "login"), nil
}
