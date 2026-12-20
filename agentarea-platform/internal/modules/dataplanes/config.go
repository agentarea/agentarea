package dataplanes

import (
	"fmt"
	"net/url"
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
	// MaxMachines caps the live machines of one workspace.
	MaxMachines int
}

// DefaultMaxMachines is a workspace's cap when AGENTAREA_DATAPLANE_MAX_MACHINES is unset.
const DefaultMaxMachines = 50

// LoadConfig reads AGENTAREA_MCP_TUNNEL_URL and AGENTAREA_DATAPLANE_MAX_MACHINES.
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
	return Config{TunnelURL: raw, MaxMachines: maxMachines}
}
