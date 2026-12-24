package netguard

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"testing"
)

type names map[string]string

func (n names) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	if a, ok := n[host]; ok {
		return []netip.Addr{netip.MustParseAddr(a)}, nil
	}
	return nil, errors.New("no such host")
}

// On 2026-11-12 somebody tried our services' names one after another and
// nothing said so.
func TestTheGuardTellsOfHostsInsideANetwork(t *testing.T) {
	policy, err := NewAddressPolicy(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	var told []string
	g := &Guard{Policy: policy, Resolver: names{"rebind.example": "127.0.0.1", "ok.example": "93.184.216.34"},
		OnRefused: func(_ context.Context, host string, _ error) { told = append(told, host) }}
	for _, u := range []string{"http://kratos-admin:80/admin/identities", "http://hydra.:4445/", "http://x.default.svc.cluster.local/", "http://metadata.google.internal/",
		"http://10.0.0.5/", "http://rebind.example/", "https://ok.example/", "https://mistyped.example/"} {
		_, err := g.CheckURL(context.Background(), u)
		if (err == nil) != (u == "https://ok.example/") {
			t.Errorf("%s: %v", u, err)
		}
	}
	want := []string{"kratos-admin", "hydra.", "x.default.svc.cluster.local", "metadata.google.internal", "10.0.0.5", "rebind.example"}
	if !slices.Equal(told, want) {
		t.Fatalf("told of %v, want %v", told, want)
	}
}
