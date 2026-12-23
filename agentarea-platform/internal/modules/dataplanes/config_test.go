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
	if err != nil || c.TunnelSecret != secret || !c.Enabled() {
		t.Fatalf("%+v %v", c, err)
	}
	if c, err := load(map[string]string{"AGENTAREA_MCP_GATEWAY_SECRET": strings.Repeat("g", 32)}); err != nil || c.Enabled() {
		t.Fatalf("the gateway secret stood in for the tunnel's: %+v %v", c, err)
	}
	if _, err := load(map[string]string{"AGENTAREA_MCP_TUNNEL_SECRET": "short"}); err == nil {
		t.Fatal("a short tunnel secret was accepted")
	}
}

// A deployment that never set the tunnel secret starts, without data planes.
func TestWithoutATunnelSecretTheDeploymentHasNoDataPlanes(t *testing.T) {
	c, err := load(map[string]string{})
	if err != nil || c.Enabled() {
		t.Fatalf("%+v %v", c, err)
	}
}

func TestTheWorkspacesThatMayHaveMachinesAreListed(t *testing.T) {
	if c, err := load(map[string]string{}); err != nil || c.Workspaces != nil {
		t.Errorf("unset limits workspaces: %v %v", c.Workspaces, err)
	}
	c, err := load(map[string]string{"AGENTAREA_DATAPLANE_WORKSPACES": " a, b ,"})
	if err != nil || len(c.Workspaces) != 2 || c.Workspaces[0] != "a" || c.Workspaces[1] != "b" {
		t.Errorf("workspaces = %q, %v", c.Workspaces, err)
	}
	if _, err := load(map[string]string{"AGENTAREA_DATAPLANE_WORKSPACES": " , "}); err == nil {
		t.Error("a list that names nobody was read as everybody")
	}
}
