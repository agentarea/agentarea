package dataplanes

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/config"
)

// LeaseTTL is how long a machine stays connected after its holder stops renewing.
const LeaseTTL = 30 * time.Second

// Config is the environment of a process that may hold machine sockets.
type Config struct {
	// TunnelURL is this process's internal address, where other control-plane
	// processes forward requests for the machines whose sockets it holds;
	// empty: the process holds no sockets and forwards to whoever does.
	TunnelURL string
	// TunnelSecret authenticates one control-plane process forwarding a
	// machine's request to the process that holds its socket; empty: the
	// deployment has no data planes.
	TunnelSecret string
	// MaxMachines caps the live machines of one workspace.
	MaxMachines int
	// Workspaces are the ids of the only workspaces that may have machines;
	// nil: every workspace may.
	Workspaces []string
}

// Enabled is a deployment with data planes: one whose processes share a tunnel secret.
func (c Config) Enabled() bool { return c.TunnelSecret != "" }

// DefaultMaxMachines is a workspace's cap when AGENTAREA_DATAPLANE_MAX_MACHINES is unset.
const DefaultMaxMachines = 50

// minTunnelSecret is the shortest tunnel secret, in bytes.
const minTunnelSecret = 32

// LoadConfig reads AGENTAREA_MCP_TUNNEL_URL, AGENTAREA_MCP_TUNNEL_SECRET,
// AGENTAREA_DATAPLANE_MAX_MACHINES and AGENTAREA_DATAPLANE_WORKSPACES.
func LoadConfig(l *config.Loader) Config {
	raw, _ := l.OptionalEnv("AGENTAREA_MCP_TUNNEL_URL")
	if raw != "" {
		if u, err := url.Parse(raw); err != nil || u.Scheme == "" || u.Host == "" {
			l.Fail("AGENTAREA_MCP_TUNNEL_URL", fmt.Errorf("must be an absolute URL, got %q", raw))
		}
	}
	maxMachines := l.IntEnv("AGENTAREA_DATAPLANE_MAX_MACHINES", DefaultMaxMachines)
	if maxMachines < 1 {
		l.Fail("AGENTAREA_DATAPLANE_MAX_MACHINES", fmt.Errorf("must be at least 1, got %d", maxMachines))
	}
	secret, _ := l.OptionalEnv("AGENTAREA_MCP_TUNNEL_SECRET")
	if secret != "" && len(secret) < minTunnelSecret {
		l.Fail("AGENTAREA_MCP_TUNNEL_SECRET", fmt.Errorf("must contain at least %d bytes", minTunnelSecret))
	}
	var only []string
	if list, ok := l.OptionalEnv("AGENTAREA_DATAPLANE_WORKSPACES"); ok {
		for _, id := range strings.Split(list, ",") {
			if id = strings.TrimSpace(id); id != "" {
				only = append(only, id)
			}
		}
		if only == nil {
			l.Fail("AGENTAREA_DATAPLANE_WORKSPACES", errors.New("names no workspace; unset it to let every workspace have machines"))
		}
	}
	return Config{TunnelURL: raw, TunnelSecret: secret, MaxMachines: maxMachines, Workspaces: only}
}
