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
}

// LoadConfig reads AGENTAREA_MCP_TUNNEL_URL.
func LoadConfig(l *config.Loader) Config {
	raw, _ := l.OptionalEnv("AGENTAREA_MCP_TUNNEL_URL")
	if raw != "" {
		if u, err := url.Parse(raw); err != nil || u.Scheme == "" || u.Host == "" {
			l.Fail("AGENTAREA_MCP_TUNNEL_URL", fmt.Errorf("must be an absolute URL, got %q", raw))
		}
	}
	return Config{TunnelURL: raw}
}
