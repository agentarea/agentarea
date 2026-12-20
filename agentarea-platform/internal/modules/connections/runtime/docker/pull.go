package docker

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/workload"
	dataplanesapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
)

// dockerHubAddress is the server address Docker names Hub's credentials by.
const dockerHubAddress = "https://index.docker.io/v1/"

// pullWithAuth pulls image through the Engine API with auth in the request
// (X-Registry-Auth). Nothing is written to disk or to the CLI's config, and
// the CLI never sees the credential.
func (b *Backend) pullWithAuth(ctx context.Context, image string, auth dataplanesapi.RegistryAuth) error {
	if b.cfg.Runtime != "docker" {
		return fmt.Errorf("the workspace's credential for registry %s needs the docker runtime; %s takes none per pull", auth.Registry, b.cfg.Runtime)
	}
	sock, err := b.engineSocket(ctx)
	if err != nil {
		return fmt.Errorf("pull %s with the workspace's credential for %s: %w", image, auth.Registry, err)
	}
	server := auth.Registry
	if server == "docker.io" {
		server = dockerHubAddress
	}
	header, err := json.Marshal(map[string]string{"username": auth.Username, "password": auth.Password, "serveraddress": server})
	if err != nil {
		return err
	}
	name, ref := splitReference(image)
	u := url.URL{Scheme: "http", Host: "docker", Path: "/images/create", RawQuery: url.Values{"fromImage": {name}, "tag": {ref}}.Encode()}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-Registry-Auth", base64.URLEncoding.EncodeToString(header))
	client := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "unix", sock)
	}}}
	defer client.CloseIdleConnections()
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("pull %s: the docker engine at %s did not answer: %w", image, sock, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Message string `json:"message"`
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		if json.Unmarshal(raw, &e) != nil || e.Message == "" {
			e.Message = strings.TrimSpace(string(raw))
		}
		return b.pullFailed(ctx, image, auth.Registry, e.Message)
	}
	scan := bufio.NewScanner(resp.Body)
	scan.Buffer(make([]byte, 64<<10), 1<<20)
	for scan.Scan() {
		var line struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(scan.Bytes(), &line) == nil && line.Error != "" {
			return b.pullFailed(ctx, image, auth.Registry, line.Error)
		}
	}
	if err := scan.Err(); err != nil {
		return fmt.Errorf("pull %s: reading the docker engine's progress: %w", image, err)
	}
	b.log.InfoContext(ctx, "MCP image pulled with the workspace's registry credential", "image", image, "registry", auth.Registry)
	return nil
}

// pullFailed keeps the engine's own text in the log and tells the caller
// what failed, naming the registry.
func (b *Backend) pullFailed(ctx context.Context, image, registry, message string) error {
	b.log.WarnContext(ctx, "the docker engine could not pull the MCP image", "image", image, "registry", registry, "output", message)
	if workload.PullRefusal(message) {
		return &workload.PullRefusedError{Registry: registry, Image: image, Authenticated: true}
	}
	return fmt.Errorf("pulling %s from registry %s failed: %s", image, registry, runtimeRefusal([]byte(message)))
}

// engineSocket is the local socket the CLI talks to; a credential goes to no
// other endpoint.
func (b *Backend) engineSocket(ctx context.Context) (string, error) {
	stdout, stderr, err := b.run.Run(ctx, "context", "inspect", "--format", "{{.Endpoints.docker.Host}}")
	if err != nil {
		return "", fmt.Errorf("find the docker engine: %w: %s", err, strings.TrimSpace(string(stderr)))
	}
	endpoint := lastLine(stdout)
	sock, ok := strings.CutPrefix(endpoint, "unix://")
	if !ok || sock == "" {
		return "", fmt.Errorf("the docker engine is at %s; a registry credential is sent only over its local socket", endpoint)
	}
	return sock, nil
}

// splitReference is an image's repository and its tag or digest; an image
// naming neither is :latest, as the CLI pulls it.
func splitReference(image string) (name, ref string) {
	if n, digest, ok := strings.Cut(image, "@"); ok {
		return n, digest
	}
	slash := strings.LastIndex(image, "/")
	if colon := strings.LastIndex(image, ":"); colon > slash {
		return image[:colon], image[colon+1:]
	}
	return image, "latest"
}
