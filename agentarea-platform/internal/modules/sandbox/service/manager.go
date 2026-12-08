package service

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/sandboxauth"
)

var errNoManagerClient = errors.New("the sandbox manager is unreachable: no outbound clients were given")

// publishedSecret is PUBLISHED_SECRET_VALUES: secrets printed in the repository.
func publishedSecret(v string) bool {
	switch v {
	case "dev-sandbox-activation-hmac-secret-change-in-prod",
		"dev-sandbox-cleanup-hmac-secret-change-in-prod-00",
		"dev-sandbox-file-auth-secret-change-in-prod-000000",
		"dev-sandbox-control-auth-secret-change-in-prod-0000",
		"dev-mcp-gateway-auth-secret-change-in-prod-00000000",
		"agentarea-dev-sandbox-activation-secret-change-me",
		"agentarea-dev-sandbox-cleanup-secret-change-me",
		"agentarea-dev-sandbox-file-secret-change-me",
		"agentarea-dev-sandbox-control-secret-change-me",
		"agentarea-dev-mcp-gateway-secret-change-me":
		return true
	}
	return false
}

// ValidateSecrets is SandboxSettings' validator: FILE and CONTROL may not
// be a value published in the repository, and sign with at least 32 bytes.
func ValidateSecrets(m Manager) error {
	for _, s := range []struct{ name, v string }{{"FILE_SECRET", m.FileSecret}, {"CONTROL_SECRET", m.ControlSecret}} {
		if s.v != "" && publishedSecret(s.v) {
			return fmt.Errorf("%s is set to a value published in the AgentArea repository; generate a new one (scripts/gen-dev-secrets.sh rotates it) and restart", s.name)
		}
		if s.v != "" && len(s.v) < 32 {
			return fmt.Errorf("AGENTAREA_SANDBOX_%s must contain at least 32 bytes", s.name)
		}
	}
	return nil
}

// managerResponse is a buffered answer of the manager.
type managerResponse struct {
	Status int
	Header http.Header
	Body   []byte
}

func (r managerResponse) text() string { return string(r.Body) }

func (s *Service) managerURL(path string, q url.Values) string {
	u := strings.TrimRight(s.d.Manager.URL, "/") + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	return u
}

// call sends one request to the manager and reads the whole answer; a
// transport failure is an error, any status is a response.
func (s *Service) call(ctx context.Context, method, rawURL string, h http.Header, body []byte, timeout time.Duration) (managerResponse, error) {
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, rd)
	if err != nil {
		return managerResponse{}, err
	}
	for k, vs := range h {
		req.Header[k] = vs
	}
	if s.http == nil {
		return managerResponse{}, errNoManagerClient
	}
	resp, err := s.http.Do(req)
	if err != nil {
		return managerResponse{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return managerResponse{}, err
	}
	return managerResponse{Status: resp.StatusCode, Header: resp.Header, Body: raw}, nil
}

// fileAuth signs one file-plane request: scope, workspace and task, over its
// method, query and body (nil for a streamed body).
func (s *Service) fileAuth(scope, workspaceID, taskID, method string, q url.Values, body []byte) (http.Header, error) {
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return nil, err
	}
	token, err := sandboxauth.Sign([]byte(s.d.Manager.FileSecret), scope,
		sandboxauth.Identity{WorkspaceID: workspaceID, TaskID: taskID},
		sandboxauth.RequestSHA256(method, q, body), s.d.Now(), sandboxauth.DefaultTokenTTL, hex.EncodeToString(nonce[:]))
	if err != nil {
		return nil, fmt.Errorf("sign sandbox file request: %w", err)
	}
	h := http.Header{}
	h.Set("Authorization", "Bearer "+token)
	return h, nil
}

// execAuth signs one POST /sandbox/exec: workspace and task, over its body.
func (s *Service) execAuth(workspaceID, taskID string, body []byte) (http.Header, error) {
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return nil, err
	}
	token, err := sandboxauth.Sign([]byte(s.d.Manager.ControlSecret), sandboxauth.ScopeExec,
		sandboxauth.Identity{WorkspaceID: workspaceID, TaskID: taskID},
		sandboxauth.BodySHA256(body), s.d.Now(), sandboxauth.DefaultTokenTTL, hex.EncodeToString(nonce[:]))
	if err != nil {
		return nil, fmt.Errorf("sign sandbox exec request: %w", err)
	}
	h := http.Header{}
	h.Set("Authorization", "Bearer "+token)
	return h, nil
}

func bearer(secret string) http.Header {
	h := http.Header{}
	h.Set("Authorization", "Bearer "+secret)
	return h
}

func decodeObject(raw []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, errors.New("JSON object expected")
	}
	return m, nil
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
