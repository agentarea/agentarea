package runs

import (
	"slices"
	"testing"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
)

type tokens struct{}

func (*tokens) Issue(authn.TurnClaims, time.Duration) (string, error) { return "", nil }
func (*tokens) Decode(string) (authn.TurnClaims, bool)                { return authn.TurnClaims{}, false }

func TestRunnerSocketsNeedTheGatewaySecret(t *testing.T) {
	var unset *tokens
	missing := NewRunnerSurface(RunnerDeps{Tokens: unset}).hostMissing()
	if !slices.Contains(missing, "turn tokens (AGENTAREA_MCP_GATEWAY_SECRET)") || !slices.Contains(missing, "live turns") {
		t.Fatalf("a nil token issuer counts as present: %v", missing)
	}
	if got := NewRunnerSurface(RunnerDeps{Tokens: &tokens{}}).hostMissing(); slices.Contains(got, "turn tokens (AGENTAREA_MCP_GATEWAY_SECRET)") {
		t.Fatalf("a token issuer counts as missing: %v", got)
	}
	if got := NewRunnerSurface(RunnerDeps{}).Missing(); slices.Contains(got, "temporal workers") || !slices.Contains(got, "live turns") {
		t.Fatalf("the upload route needs live turns and nothing only the sockets need: %v", got)
	}
}
