package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/netguard"
)

// RevokeUserGrants ends every OAuth grant userID gave: the access and refresh
// tokens of its MCP clients and CLI, and its sign-in at the authorization server.
func (s *Service) RevokeUserGrants(ctx context.Context, userID string) error {
	base := strings.TrimRight(s.d.Config.HydraAdminURL, "/") + "/admin/oauth2/auth/sessions/"
	return errors.Join(s.revoke(ctx, base+"consent?all=true&subject="+url.QueryEscape(userID)), s.revoke(ctx, base+"login?subject="+url.QueryEscape(userID)))
}

func (s *Service) revoke(ctx context.Context, target string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, target, nil)
	if err != nil {
		return err
	}
	resp, err := s.httpClient(netguard.Internal, discoveryTimeout, false).Do(req)
	if err != nil {
		return fmt.Errorf("revoke OAuth grants: %w", netguard.SafeURLError(err))
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	// 404 is a person who never signed in through it.
	if resp.StatusCode >= http.StatusBadRequest && resp.StatusCode != http.StatusNotFound {
		return fmt.Errorf("revoke OAuth grants: Hydra answered HTTP %d", resp.StatusCode)
	}
	return nil
}
