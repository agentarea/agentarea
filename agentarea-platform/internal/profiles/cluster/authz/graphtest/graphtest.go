// Package graphtest opens a fresh OpenFGA store with the packaged model for
// tests that need the real graph.
package graphtest

import (
	"context"
	"log/slog"
	"os"
	"strconv"
	"testing"
	"time"

	"go.opentelemetry.io/otel/metric/noop"

	kauthz "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/profiles/cluster/authz"
)

// Open bootstraps a store of its own on AGENTAREA_TEST_OPENFGA_URL and skips
// when it is unset.
func Open(t testing.TB) (*authz.Client, kauthz.Config) {
	t.Helper()
	url := os.Getenv("AGENTAREA_TEST_OPENFGA_URL")
	if url == "" {
		t.Skip("AGENTAREA_TEST_OPENFGA_URL is not set")
	}
	cfg := kauthz.Config{
		Backend:    "openfga",
		URL:        url,
		Timeout:    10 * time.Second,
		Bootstrap:  true,
		ApplyModel: true,
		StoreName:  "aa-go-authz-" + strconv.FormatInt(time.Now().UnixNano(), 36),
	}
	c, settled, err := authz.Open(context.Background(), cfg, authz.Options{Log: slog.New(slog.DiscardHandler), Meter: noop.NewMeterProvider().Meter("test")})
	if err != nil {
		t.Fatal(err)
	}
	if settled.StoreID == "" || settled.ModelID == "" {
		t.Fatalf("bootstrap settled on %+v", settled)
	}
	return c, cfg
}
