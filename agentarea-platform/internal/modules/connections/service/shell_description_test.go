package service

import (
	"strings"
	"testing"
)

// An agent that downloaded into ~ told a client her files were gone after the sandbox was
// recreated between messages: the shell must say only the working directory is kept.
func TestTheShellSaysOnlyTheWorkingDirectoryIsKeptBetweenMessages(t *testing.T) {
	for _, ts := range sandboxToolsets() {
		if ts.Namespace != "agentarea/shell" {
			continue
		}
		cmd, _ := ts.Methods[0].Parameters["properties"].(map[string]any)["command"].(map[string]any)["description"].(string)
		if !strings.Contains(cmd, "recreated between messages") || !strings.Contains(cmd, "only the working directory is kept") {
			t.Fatalf("bash command description: %q", cmd)
		}
		return
	}
	t.Fatal("no agentarea/shell toolset")
}
