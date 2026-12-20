package api

import (
	"fmt"
	"log/slog"
	"regexp"
	"strings"
)

// dockerHub is Docker Hub under the one name a credential and an image share.
const dockerHub = "docker.io"

var registryHostRE = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]*[a-z0-9])?)*(?::[0-9]{1,5})?$`)

func canonical(host string) string {
	switch host {
	case "index.docker.io", "registry-1.docker.io":
		return dockerHub
	}
	return host
}

// RegistryHost is the registry an image is pulled from, as a registered
// credential names it: an image with no registry part is Docker Hub's.
func RegistryHost(image string) string {
	first, _, found := strings.Cut(image, "/")
	if !found || (!strings.ContainsAny(first, ".:") && first != "localhost") {
		return dockerHub
	}
	return canonical(strings.ToLower(first))
}

// NormalizeRegistry reads the registry a workspace registers a credential
// for: a host with an optional port, as an image names it; a scheme and the
// "/v1/" Docker Hub's index address carries are dropped.
func NormalizeRegistry(registry string) (string, error) {
	h := strings.ToLower(strings.TrimSpace(registry))
	h = strings.TrimPrefix(strings.TrimPrefix(h, "https://"), "http://")
	if host, path, found := strings.Cut(h, "/"); found {
		if path != "" && path != "v1/" && path != "v1" {
			return "", fmt.Errorf("registry %q names a path; give its host, such as ghcr.io", registry)
		}
		h = host
	}
	if h == "" || len(h) > 255 || !registryHostRE.MatchString(h) {
		return "", fmt.Errorf("registry %q is not a host[:port]", registry)
	}
	return canonical(h), nil
}

// RegistryAuth is a credential for one pull from Registry, resolved from the
// workspace's secret at the moment the workload starts. It is never printed.
type RegistryAuth struct {
	Registry string `json:"registry"`
	Username string `json:"username"`
	Password string `json:"password"`
}

// String names the registry and user, never the password.
func (a RegistryAuth) String() string {
	return fmt.Sprintf("registry credential %s@%s", a.Username, a.Registry)
}

// LogValue keeps the password out of every log line.
func (a RegistryAuth) LogValue() slog.Value {
	return slog.GroupValue(slog.String("registry", a.Registry), slog.String("username", a.Username))
}
