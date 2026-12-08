package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/durable"
	modelsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/models/api"
)

func refusal(cause string, status int) error {
	return &durable.ApplicationError{Type: "LLMProviderHTTPError", Message: "refused", NonRetryable: true,
		Details: []any{map[string]any{"llm_failure": map[string]any{"cause": cause, "status": status}}}}
}

func TestARefusalOfThePlatformsProviderIsLoggedForTheAlert(t *testing.T) {
	platform := modelsapi.ResolvedModel{ManagedBy: modelsapi.ManagedByPlatform, ProviderConfigID: "cfg-1"}
	cases := []struct {
		name  string
		model modelsapi.ResolvedModel
		err   error
		want  bool
	}{
		{"out of credits", platform, refusal("provider_out_of_credits", 402), true},
		{"key limit", platform, refusal("provider_auth", 403), true},
		{"key rejected", platform, refusal("provider_auth", 401), true},
		{"the workspace's own key", modelsapi.ResolvedModel{ProviderConfigID: "cfg-2"}, refusal("provider_out_of_credits", 402), false},
		{"a rate limit", platform, refusal("rate_limited", 429), false},
		{"no classified failure", platform, errors.New("boom"), false},
	}
	for _, tc := range cases {
		var buf bytes.Buffer
		reportPlatformRefusal(context.Background(), slog.New(slog.NewJSONHandler(&buf, nil)), Principal{WorkspaceID: "ws-1"}, tc.model, "task-1", tc.err)
		if got := buf.Len() > 0; got != tc.want {
			t.Fatalf("%s: logged %q", tc.name, buf.String())
		}
		if !tc.want {
			continue
		}
		var line map[string]any
		if err := json.Unmarshal(buf.Bytes(), &line); err != nil {
			t.Fatal(err)
		}
		if line["level"] != "ERROR" || line["msg"] != "platform model provider refused" || line["fault"] != "platform" ||
			line["provider_config_id"] != "cfg-1" || line["workspace_id"] != "ws-1" || line["task_id"] != "task-1" ||
			line["cause"] == nil || line["status"] == nil {
			t.Fatalf("%s: line = %v", tc.name, line)
		}
	}
}
