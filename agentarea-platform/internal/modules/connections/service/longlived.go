package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/netguard"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
)

// cfgLongLivedToken is the catalog profile's and the auth config's key of a longLivedToken.
const cfgLongLivedToken = "long_lived_token"

// credRenewAt is when a long-lived token should next be renewed. Half its life
// is left by then: one that has ended cannot be renewed, so an account must be
// used once in that half.
const credRenewAt = "renew_at"

// longLivedRetry is how long a renewal that failed waits, the token still working.
const longLivedRetry = time.Hour

// longLivedToken is how a provider without refresh tokens (Instagram, Threads)
// keeps a sign-in alive: the code's short token is exchanged for a long one,
// which renews itself while it is still valid.
type longLivedToken struct {
	ExchangeURL, ExchangeGrant, RefreshURL, RefreshGrant string
}

// longLivedTokenOf reads the declaration; nil when it is absent or incomplete.
func longLivedTokenOf(raw any) *longLivedToken {
	m, ok := raw.(map[string]any)
	if !ok {
		return nil
	}
	l := longLivedToken{
		ExchangeURL: oaPyStr(m["exchange_url"]), ExchangeGrant: oaPyStr(m["exchange_grant_type"]),
		RefreshURL: oaPyStr(m["refresh_url"]), RefreshGrant: oaPyStr(m["refresh_grant_type"]),
	}
	if l.ExchangeURL == "" || l.ExchangeGrant == "" || l.RefreshURL == "" || l.RefreshGrant == "" {
		return nil
	}
	return &l
}

func (l *longLivedToken) config() map[string]any {
	return map[string]any{
		"exchange_url": l.ExchangeURL, "exchange_grant_type": l.ExchangeGrant,
		"refresh_url": l.RefreshURL, "refresh_grant_type": l.RefreshGrant,
	}
}

// staysWithin reports that tokens and the client secret go only to the API's own origins.
func (l *longLivedToken) staysWithin(origins []string) bool {
	return slices.Contains(origins, oaUrlOrigin(l.ExchangeURL)) && slices.Contains(origins, oaUrlOrigin(l.RefreshURL))
}

func (s *Service) exchangeForLongLived(ctx context.Context, a domain.AuthConfig, l *longLivedToken, short, secret string) (map[string]any, error) {
	data, status, err := s.longLivedRequest(ctx, a, l, l.ExchangeURL, url.Values{
		"grant_type": {l.ExchangeGrant}, "client_secret": {secret}, "access_token": {short},
	})
	if err == nil && (status < 200 || status >= 300 || data == nil) {
		err = fmt.Errorf("long-lived token endpoint answered %d", status)
	}
	return data, err
}

func (s *Service) renewLongLived(ctx context.Context, a domain.AuthConfig, l *longLivedToken, token string) (map[string]any, int, error) {
	return s.longLivedRequest(ctx, a, l, l.RefreshURL, url.Values{"grant_type": {l.RefreshGrant}, "access_token": {token}})
}

// longLivedRequest is a GET with the grant in its query, the one form these
// endpoints take; an error never quotes the URL.
func (s *Service) longLivedRequest(ctx context.Context, a domain.AuthConfig, l *longLivedToken, endpoint string, q url.Values) (map[string]any, int, error) {
	app, err := s.platformApp(a)
	if err != nil {
		return nil, 0, err
	}
	if app != nil && !l.staysWithin(app.ResourceOrigins) {
		return nil, 0, &domain.Invalid{Msg: fmt.Sprintf("Auth config %s may not send the platform OAuth app's credentials to its long-lived token endpoint.", a.ID)}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?"+q.Encode(), nil)
	if err != nil {
		return nil, 0, netguard.SafeURLError(err)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := s.httpClient(netguard.Member, tokenTimeout, false).Do(req)
	if err != nil {
		return nil, 0, netguard.SafeURLError(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxOAuthBody))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, resp.StatusCode, nil
	}
	data, err := oaDecodeObject(body)
	if err != nil {
		return nil, resp.StatusCode, nil
	}
	return data, resp.StatusCode, nil
}

// oaTokenAnswer is a token endpoint's answer, out of the one-item "data" list
// Instagram documents it in.
func oaTokenAnswer(data map[string]any) map[string]any {
	if _, ok := data["access_token"]; ok {
		return data
	}
	if l, ok := data["data"].([]any); ok && len(l) == 1 {
		if m, ok := l[0].(map[string]any); ok {
			return m
		}
	}
	return data
}

// renewalDue reports a long-lived token that still works but should be renewed now.
func (s *Service) renewalDue(a domain.AuthConfig, creds map[string]any) bool {
	if longLivedTokenOf(a.Config[cfgLongLivedToken]) == nil {
		return false
	}
	at, ok := oaPyFloat(creds[credRenewAt])
	return ok && s.unixNow() >= at
}

// setLongLivedExpiry is setExpiry with the time to renew.
func (s *Service) setLongLivedExpiry(creds map[string]any, expiresIn any) {
	s.setExpiry(creds, expiresIn)
	delete(creds, credRenewAt)
	if exp, ok := oaPyFloat(creds["expires_at"]); ok {
		creds[credRenewAt] = (s.unixNow() + exp) / 2
	}
}
