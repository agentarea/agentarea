package dataplanes

import (
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/config"
)

func load(env map[string]string) (Config, error) {
	l := config.New(func(k string) (string, bool) { v, ok := env[k]; return v, ok })
	c := LoadConfig(l)
	return c, l.Err()
}

func TestForwardingBetweenProcessesHasItsOwnSecret(t *testing.T) {
	secret := strings.Repeat("t", 32)
	c, err := load(map[string]string{"AGENTAREA_MCP_TUNNEL_SECRET": secret, "AGENTAREA_MCP_GATEWAY_SECRET": strings.Repeat("g", 32)})
	if err != nil || c.TunnelSecret != secret {
		t.Fatalf("%+v %v", c, err)
	}
	if _, err := load(map[string]string{"AGENTAREA_MCP_GATEWAY_SECRET": strings.Repeat("g", 32)}); err == nil ||
		!strings.Contains(err.Error(), "AGENTAREA_MCP_TUNNEL_SECRET") {
		t.Fatalf("the gateway secret stood in for the tunnel's: %v", err)
	}
	if _, err := load(map[string]string{"AGENTAREA_MCP_TUNNEL_SECRET": "short"}); err == nil {
		t.Fatal("a short tunnel secret was accepted")
	}
}
