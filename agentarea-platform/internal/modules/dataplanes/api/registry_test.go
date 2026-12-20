package api

import (
	"strings"
	"testing"
)

func TestRegistryHostOfAnImage(t *testing.T) {
	for image, want := range map[string]string{
		"nginx":                               "docker.io",
		"nginx:1.27":                          "docker.io",
		"library/nginx@sha256:" + hex64:       "docker.io",
		"acme/server:1":                       "docker.io",
		"docker.io/acme/server:1":             "docker.io",
		"index.docker.io/acme/server":         "docker.io",
		"registry-1.docker.io/acme/server":    "docker.io",
		"ghcr.io/acme/server:1":               "ghcr.io",
		"GHCR.io/acme/server":                 "ghcr.io",
		"registry.example.com:5000/a/b:c":     "registry.example.com:5000",
		"localhost/acme/server":               "localhost",
		"localhost:5000/acme/server":          "localhost:5000",
		"europe-docker.pkg.dev/p/r/image:tag": "europe-docker.pkg.dev",
	} {
		if got := RegistryHost(image); got != want {
			t.Errorf("RegistryHost(%q) = %q, want %q", image, got, want)
		}
	}
}

const hex64 = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef" // pragma: allowlist secret

func TestARegisteredRegistryIsNormalisedLikeAnImageHost(t *testing.T) {
	for in, want := range map[string]string{
		"ghcr.io":                      "ghcr.io",
		" GHCR.IO ":                    "ghcr.io",
		"https://ghcr.io/":             "ghcr.io",
		"https://index.docker.io/v1/":  "docker.io",
		"registry-1.docker.io":         "docker.io",
		"registry.example.com:5000":    "registry.example.com:5000",
		"http://registry.example.com/": "registry.example.com",
	} {
		got, err := NormalizeRegistry(in)
		if err != nil || got != want {
			t.Errorf("NormalizeRegistry(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "ghcr.io/acme", "-ghcr.io", "ghcr.io:99999999", "user@ghcr.io", "ghcr io"} {
		if got, err := NormalizeRegistry(bad); err == nil {
			t.Errorf("NormalizeRegistry(%q) = %q, want an error", bad, got)
		}
	}
}

func TestRegistryAuthNeverPrintsItsPassword(t *testing.T) {
	a := RegistryAuth{Registry: "ghcr.io", Username: "bot", Password: "s3cret-token"}
	for _, s := range []string{a.String(), a.LogValue().String()} {
		if s == "" || strings.Contains(s, "s3cret-token") {
			t.Fatalf("printed %q", s)
		}
	}
}
