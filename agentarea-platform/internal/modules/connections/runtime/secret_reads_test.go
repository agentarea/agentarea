package runtime

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"
)

// Starting a container records which secrets it read and why, never their values.
func TestAContainerStartRecordsItsSecretReads(t *testing.T) {
	var logs bytes.Buffer
	d := testDeps(&fakeBackend{}, time.Second)
	d.Log = slog.New(slog.NewJSONHandler(&logs, nil))
	d.Secrets = fakeSecrets{values: map[string]string{"github_token": "ghp_x", InstanceSecretName("inst-1", "API_KEY"): "k1"}}
	if _, err := build(t, d, map[string]any{
		"type": "command", "command": "uvx",
		"environment": map[string]any{"PLAIN": "v", "TOKEN": map[string]any{"secret_name": "github_token"}},
		"env_vars":    []any{"API_KEY"},
	}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(logs.String(), "ghp_x") || strings.Contains(logs.String(), `"k1"`) {
		t.Fatalf("a secret value was logged: %s", logs.String())
	}
	var found bool
	for _, line := range strings.Split(strings.TrimSpace(logs.String()), "\n") {
		var rec struct {
			Audit, WorkspaceID, InstanceID, Purpose string
			Names                                   []string `json:"secret_names"`
		}
		if json.Unmarshal([]byte(line), &rec) != nil || rec.Audit != "secret_accessed" {
			continue
		}
		var raw map[string]any
		_ = json.Unmarshal([]byte(line), &raw)
		found = raw["workspace_id"] == "ws-1" && raw["instance_id"] == "inst-1" && rec.Purpose == "container_start" &&
			len(rec.Names) == 2 && strings.Contains(strings.Join(rec.Names, ","), "github_token") &&
			strings.Contains(strings.Join(rec.Names, ","), InstanceSecretName("inst-1", "API_KEY"))
	}
	if !found {
		t.Fatalf("no secret_accessed record for the start:\n%s", logs.String())
	}
}
