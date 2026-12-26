package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/money"
	knetguard "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/netguard"
	"github.com/agentarea/agentarea/agentarea-platform/internal/profiles/cluster/netguard"
)

// newModelsAccess is an access whose workspace has chat models at endpoint.
func newModelsAccess(t *testing.T, endpoint string, models ...string) *access {
	t.Helper()
	a := newAccessWith(t, func(d *coreDeps) {
		trust, err := netguard.LoadTrust("")
		if err != nil {
			t.Fatal(err)
		}
		if d.Outbound, err = netguard.New(knetguard.Config{AllowPrivate: true}, trust, slog.New(slog.DiscardHandler), netguard.Options{}); err != nil {
			t.Fatal(err)
		}
		d.Extensions = &extensions{CustomerPricing: money.USDAtProviderCost{}}
	})
	if err := a.d.Global().Write(context.Background(), func(ctx context.Context, q db.Querier) error {
		return a.m.governance.ProvisionDefaults(ctx, q, a.ws, "owner")
	}); err != nil {
		t.Fatal(err)
	}
	spec, config, ws := uuid.New(), uuid.New(), a.ws.ID()
	a.exec(`INSERT INTO provider_specs (id, provider_key, name, provider_type, is_builtin, workspace_id, created_by, requires_api_key, auth)
		VALUES ($1, $2, 'Fake', 'openai', false, $3, 'owner', false, 'none')`, spec, "fake-"+spec.String(), ws)
	a.exec(`INSERT INTO provider_configs (id, provider_spec_id, name, is_active, is_public, workspace_id, created_by, endpoint_url)
		VALUES ($1, $2, 'Fake', true, false, $3, 'owner', $4)`, config, spec, ws, endpoint)
	for _, name := range models {
		model := uuid.New()
		a.exec(`INSERT INTO model_specs (id, provider_spec_id, model_name, display_name, is_active, workspace_id, created_by, kind, context_window, input_cost_per_token, output_cost_per_token)
			VALUES ($1, $2, $3, $3, true, $4, 'owner', 'chat', 1000, 0.01, 0.1)`, model, spec, name, ws)
		a.exec(`INSERT INTO model_instances (id, provider_config_id, model_spec_id, name, is_active, is_public, workspace_id, created_by)
			VALUES (gen_random_uuid(), $1, $2, $3, true, false, $4, 'owner')`, config, model, "My "+name, ws)
	}
	return a
}

// fakeProvider answers as an OpenAI provider does, by the model asked for.
func fakeProvider(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Model    string
		Messages []struct{ Role string }
	}
	raw, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(raw, &in)
	if in.Model == "refused" {
		http.Error(w, `{"error":{"message":"bad key sk-provider"}}`, http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	say := func(delta, finish string) {
		_, _ = fmt.Fprintf(w, `data: {"choices":[{"index":0,"delta":%s,"finish_reason":%s}]}`+"\n\n", delta, finish)
	}
	if in.Model == "tool" && in.Messages[len(in.Messages)-1].Role == "user" {
		say(`{"tool_calls":[{"index":0,"id":"c1","type":"function","function":{"name":"find","arguments":"{\"q\":"}}]}`, "null")
		say(`{"tool_calls":[{"index":0,"function":{"arguments":"\"x\"}"}}]}`, `"tool_calls"`)
	} else {
		say(`{"content":"Hel"}`, "null")
		say(`{"content":"lo"}`, "null")
		if in.Model == "breaks" {
			_, _ = io.WriteString(w, `data: {"error":{"message":"overloaded","code":503}}`+"\n\n")
			return
		}
		say(`{}`, `"stop"`)
	}
	_, _ = io.WriteString(w, `data: {"choices":[],"usage":{"prompt_tokens":3,"completion_tokens":2,"total_tokens":5}}`+"\n\ndata: [DONE]\n\n")
}

func TestAModelsOnlyKeyCallsAModelAndReachesNothingElse(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(fakeProvider))
	defer provider.Close()
	a := newModelsAccess(t, provider.URL, "text", "refused")
	made := a.must(a.call(a.session("owner"), http.MethodPost, a.in("/api-keys/"), map[string]any{"name": "app", "models_only": true}), http.StatusCreated, "create").json()
	if made["models_only"] != true || !strings.HasPrefix(made["token"].(string), "sk_aam_") {
		t.Fatalf("%v", made)
	}
	key, id := made["token"].(string), made["id"].(string)

	if list := a.must(a.call(key, http.MethodGet, a.in("/llm/models"), nil), http.StatusOK, "models"); !strings.Contains(list.body, `"name":"My text"`) {
		t.Fatal(list.body)
	}
	ask := func(model string, stream bool) reply {
		return a.call(key, http.MethodPost, a.in("/llm/chat/completions"), map[string]any{"model": model, "stream": stream, "messages": []any{map[string]any{"role": "user", "content": "hi"}}})
	}
	if r := a.must(ask("My text", false), http.StatusOK, "chat"); !strings.Contains(r.body, `"content":"Hello"`) {
		t.Fatal(r.body)
	}
	if r := a.must(ask("text", true), http.StatusOK, "stream"); !strings.Contains(r.body, `"content":"Hel"`) || !strings.HasSuffix(r.body, "data: [DONE]\n\n") {
		t.Fatal(r.body)
	}
	if n := a.count(`SELECT count(*) FROM cost_entries WHERE workspace_id = $1 AND created_by = 'owner' AND agent_id IS NULL AND amount = 0.23 AND payer = 'workspace'
		AND evidence->>'purpose' = 'app' AND evidence->>'api_key_id' = $2`, a.ws.ID(), id); n != 2 {
		t.Fatalf("%d ledger lines, want one a call", n)
	}
	if r := a.must(ask("refused", true), http.StatusBadGateway, "the provider's refusal"); !strings.Contains(r.body, `"code":"provider_auth"`) || strings.Contains(r.body, "sk-provider") {
		t.Fatal(r.body)
	}
	a.must(ask("absent", false), http.StatusNotFound, "an absent model")

	for method, paths := range map[string][]string{
		http.MethodGet:  {a.in("/agents/"), a.in("/model-instances/"), a.in("/provider-configs/"), a.in("/api-keys/"), "/v1/me/tasks", "/v1/me/events", "/v1/me/alerts"},
		http.MethodPost: {a.in("/api-keys/"), a.in("/projects/")},
	} {
		for _, p := range paths {
			if r := a.call(key, method, p, nil); r.status != http.StatusForbidden || !strings.Contains(r.body, "only calls the workspace's models") {
				t.Errorf("%s %s: %d %s", method, p, r.status, r.body)
			}
		}
	}
	if p, err := a.gate.Optional(context.Background(), key, "mcp", true); p != nil || err != nil {
		t.Errorf("MCP admits the key: %+v %v", p, err)
	}
	a.must(a.call(a.session("owner"), http.MethodDelete, a.in("/api-keys/"+id), nil), http.StatusNoContent, "revoke")
	a.must(ask("text", false), http.StatusUnauthorized, "a revoked key")
}
