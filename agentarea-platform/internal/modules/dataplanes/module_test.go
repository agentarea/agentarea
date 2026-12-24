package dataplanes

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/redis/go-redis/v9"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/tunnel"
)

type noDB struct{ db.Database }

type noGraph struct {
	authz.Checker
	authz.BatchChecker
	authz.Writer
}

type noBlocks struct{ authn.Blocks }

// refusing throttles every join, so a mounted join answers without the database.
type refusing struct{}

func (refusing) Take(context.Context, string, string, int) (bool, int, error) { return false, 1, nil }

func machineRoutes(t *testing.T, d Deps) *http.ServeMux {
	t.Helper()
	d.DB, d.Log = noDB{}, slog.New(slog.NewTextHandler(io.Discard, nil))
	m, err := New(d)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	m.MachineRoutes(mux)
	return mux
}

func status(mux *http.ServeMux, method, path string) int {
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(`{}`)))
	return w.Code
}

// Without a tunnel secret a process needs neither the graph nor Redis, and
// no machine can join, connect or be forwarded to.
func TestWithoutDataPlanesNoMachineRouteIsMounted(t *testing.T) {
	mux := machineRoutes(t, Deps{Config: Config{TunnelURL: "http://10.0.0.1:8000", MaxMachines: 1}})
	for _, r := range [][2]string{{http.MethodPost, tunnel.JoinPath}, {http.MethodGet, tunnel.ConnectPath}, {http.MethodPost, tunnel.ForwardPrefix + "x/y"}} {
		if code := status(mux, r[0], r[1]); code != http.StatusNotFound {
			t.Fatalf("%s %s: %d", r[0], r[1], code)
		}
	}
}

func TestWithDataPlanesMachinesJoin(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1"})
	t.Cleanup(func() { _ = rdb.Close() })
	mux := machineRoutes(t, Deps{Graph: noGraph{}, Blocks: noBlocks{}, Redis: rdb, Limiter: refusing{}, Forward: http.DefaultTransport,
		Config: Config{TunnelURL: "http://10.0.0.1:8000", TunnelSecret: strings.Repeat("t", 32), MaxMachines: 1}})
	if code := status(mux, http.MethodPost, tunnel.JoinPath); code != http.StatusTooManyRequests {
		t.Fatalf("join: %d", code)
	}
}

// A role that forgot the block list must not start and then fail every join.
func TestDataPlanesDoNotStartWithoutTheBlockList(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1"})
	t.Cleanup(func() { _ = rdb.Close() })
	_, err := New(Deps{DB: noDB{}, Graph: noGraph{}, Redis: rdb, Limiter: refusing{}, Forward: http.DefaultTransport,
		Config: Config{TunnelURL: "http://10.0.0.1:8000", TunnelSecret: strings.Repeat("t", 32), MaxMachines: 1}})
	if err == nil || !strings.Contains(err.Error(), "block list") {
		t.Fatalf("started: %v", err)
	}
}
