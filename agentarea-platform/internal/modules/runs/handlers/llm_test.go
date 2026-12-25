package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/durable"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	modelsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/models/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/service"
)

type fakeAppModels struct {
	who    api.ModelCallFor
	got    service.AppCall
	chunks []modelsapi.Chunk
	reply  modelsapi.Reply
	err    error
	wait   time.Duration
}

func (f *fakeAppModels) AppModels(context.Context, scope.Workspace) ([]modelsapi.InstanceName, error) {
	return []modelsapi.InstanceName{{ID: "i1", Name: "Kimi", ModelName: "kimi-k2.6"}}, nil
}

func (f *fakeAppModels) AppModel(_ context.Context, _ scope.Workspace, ref string) (modelsapi.InstanceName, error) {
	if errors.Is(f.err, modelsapi.ErrNotFound) {
		return modelsapi.InstanceName{}, f.err
	}
	return modelsapi.InstanceName{ID: "id of " + ref, ModelName: "kimi-k2.6"}, nil
}

func (f *fakeAppModels) CallModel(_ context.Context, _ scope.Workspace, who api.ModelCallFor, in service.AppCall) (modelsapi.Reply, error) {
	f.who, f.got = who, in
	time.Sleep(f.wait)
	if in.OnChunk != nil {
		for _, c := range f.chunks {
			in.OnChunk(c)
		}
	}
	return f.reply, f.err
}

type noTokens struct{}

func (noTokens) Take(context.Context, string, string, int) (bool, int, error) { return false, 7, nil }

func callLLM(t *testing.T, m *fakeAppModels, rate httpx.RateLimiter, refuse error, method, path, body string) (*http.Response, string) {
	t.Helper()
	log := slog.New(slog.DiscardHandler)
	errs := httpx.NewErrors("http://api", log)
	ws, _ := scope.NewWorkspace("ws-1", "acme")
	r := chi.NewRouter()
	h := NewLLM(m, rate, log)
	h.heartbeat = 20 * time.Millisecond
	MountLLM(r, errs, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if refuse != nil {
				errs.Write(w, r, refuse)
				return
			}
			p := authn.Principal{UserID: "u1", Credential: &authn.Credential{Kind: authn.KindAPIKey, KeyID: "k1"}}
			next.ServeHTTP(w, r.WithContext(authn.WithCaller(r.Context(), authn.Caller{Principal: p, Workspace: ws})))
		})
	}, h)
	srv := httptest.NewServer(r)
	defer srv.Close()
	req, _ := http.NewRequest(method, srv.URL+"/v1/workspaces/acme/llm"+path, strings.NewReader(body))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	return resp, string(raw)
}

const hello = `"model":"kimi-k2.6","messages":[{"role":"user","content":"hi"}]`

func TestAnAppsChatCallCarriesTheWholeRequest(t *testing.T) {
	m := &fakeAppModels{reply: modelsapi.Reply{Content: "", ToolCalls: []modelsapi.ToolCall{{ID: "c1", Name: "find", Arguments: `{"q":"<a>"}`}},
		Usage: modelsapi.Usage{Prompt: 5, Completion: 2, Total: 7, CachedPrompt: 3}, FinishReason: "stop"}}
	resp, body := callLLM(t, m, nil, nil, "POST", "/chat/completions", `{"model":"kimi-k2.6","temperature":0,"max_completion_tokens":50,"n":1,"top_p":1.0,"stop":null,"user":"x",
		"messages":[{"role":"developer","content":"be brief"},{"role":"user","content":[{"type":"text","text":"see"},{"type":"image_url","image_url":{"url":"data:image/png;base64,AA"}}]},
			{"role":"assistant","content":null,"tool_calls":[{"id":"c0","type":"function","function":{"name":"find","arguments":"{}"}}]},{"role":"tool","tool_call_id":"c0","content":"none"}],
		"tools":[{"type":"function","function":{"name":"find","description":"d","parameters":{"type":"object"}}}],"tool_choice":"auto",
		"response_format":{"type":"json_schema","json_schema":{"name":"r","strict":true,"schema":{"type":"object"}}}}`)
	if resp.StatusCode != 200 {
		t.Fatalf("%d %s", resp.StatusCode, body)
	}
	g := m.got
	if m.who.UserID != "u1" || m.who.APIKeyID != "k1" { // pragma: allowlist secret
		t.Fatalf("%+v", m.who)
	}
	if g.Model != "id of kimi-k2.6" || g.Temperature == nil || *g.Temperature != 0 || *g.MaxTokens != 50 ||
		len(g.Messages) != 4 || g.Messages[0].Role != "system" || g.Messages[0].Content != "be brief" || g.Messages[1].Parts[1].ImageURL != "data:image/png;base64,AA" ||
		g.Messages[2].ToolCalls[0].Name != "find" || g.Messages[3].ToolCallID != "c0" || g.Tools[0].Name != "find" || g.ResponseSchema["type"] != "object" || !g.ResponseStrict {
		t.Fatalf("%+v", g)
	}
	var out struct {
		Object  string
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Content   *string
				ToolCalls []struct{ Function struct{ Arguments string } } `json:"tool_calls"`
			}
		}
		Usage struct {
			Prompt int `json:"prompt_tokens"`
		}
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatal(err)
	}
	c := out.Choices[0]
	if out.Object != "chat.completion" || c.FinishReason != "tool_calls" || c.Message.Content != nil || c.Message.ToolCalls[0].Function.Arguments != `{"q":"<a>"}` || out.Usage.Prompt != 5 {
		t.Fatal(body)
	}
}

func TestAnAppsChatStreams(t *testing.T) {
	m := &fakeAppModels{chunks: []modelsapi.Chunk{{Delta: "hm", Thinking: true}, {Delta: "he"}, {Delta: "y"}}, reply: modelsapi.Reply{Content: "hey", Usage: modelsapi.Usage{Total: 7}, FinishReason: "length"}}
	resp, body := callLLM(t, m, nil, nil, "POST", "/chat/completions", `{`+hello+`,"stream":true,"stream_options":{"include_usage":true}}`)
	if !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatal(resp.Header)
	}
	at := 0
	for _, want := range []string{`"role":"assistant"`, `"reasoning_content":"hm"`, `"content":"he"`, `"content":"y"`, `"finish_reason":"length"`, `"total_tokens":7`, "data: [DONE]\n\n"} {
		i := strings.Index(body[at:], want)
		if i < 0 {
			t.Fatalf("%s is missing or out of order in\n%s", want, body)
		}
		at += i
	}
}

func TestAnAppsRefusalsAreOpenAIErrors(t *testing.T) {
	failure := func(cause string) error {
		return &durable.ApplicationError{Type: "LLMProviderHTTPError", Message: "secret words", Details: []any{map[string]any{"llm_failure": map[string]any{"cause": cause, "message": "public words"}}}}
	}
	denied := func(code string) error {
		return &durable.ApplicationError{Type: "GovernanceDeniedError", Message: "billing: no", Details: []any{map[string]any{"reason": "top up", "metadata": map[string]any{"entitlement_code": code}}}}
	}
	for name, tc := range map[string]struct {
		body    string
		err     error
		refuse  error
		rate    httpx.RateLimiter
		status  int
		message string
	}{
		"not json":            {body: `[`, status: 400, message: "the body is not a JSON object"},
		"no messages":         {body: `{"model":"m"}`, status: 400, message: "messages is required"},
		"dropped parameter":   {body: `{` + hello + `,"top_p":0.5,"seed":1}`, status: 400, message: "not supported here: seed, top_p"},
		"json_object":         {body: `{` + hello + `,"response_format":{"type":"json_object"}}`, status: 400, message: "response_format must be text or json_schema with a schema"},
		"unknown model":       {err: modelsapi.ErrNotFound, status: 404, message: "The workspace has no such chat model for apps; GET /llm/models lists them"},
		"cap":                 {err: &durable.ApplicationError{Type: "SpendCapReachedError", Message: "cap reached"}, status: 402, message: "cap reached"},
		"no money":            {err: denied("insufficient_balance"), status: 402, message: "top up"},
		"billing down":        {err: denied("billing_unavailable"), status: 503, message: "top up"},
		"provider's key":      {err: failure("provider_auth"), status: 502, message: "public words"},
		"provider busy":       {err: failure("rate_limited"), status: 429, message: "public words"},
		"too long":            {err: failure("context_window_exceeded"), status: 400, message: "public words"},
		"unclassified":        {err: &durable.ApplicationError{Type: "X", Message: "secret words"}, status: 502, message: "The model call failed"},
		"too many":            {rate: noTokens{}, status: 429, message: "Rate limit exceeded"},
		"refused at the door": {refuse: httpx.HTTPError(401, "Invalid or expired API key"), status: 401, message: "Invalid or expired API key"},
	} {
		if tc.body == "" {
			tc.body = `{` + hello + `,"stream":true}`
		}
		resp, body := callLLM(t, &fakeAppModels{err: tc.err}, tc.rate, tc.refuse, "POST", "/chat/completions", tc.body)
		var out struct {
			Detail string
			Error  struct{ Message, Type, Code string }
		}
		_ = json.Unmarshal([]byte(body), &out)
		if resp.StatusCode != tc.status || out.Error.Message != tc.message || out.Detail != tc.message || out.Error.Type == "" || strings.Contains(body, "secret") {
			t.Errorf("%s: %d %s", name, resp.StatusCode, body)
		}
	}
}

func TestAFailureAfterTheAnswerBeganEndsTheStreamWithAnError(t *testing.T) {
	m := &fakeAppModels{chunks: []modelsapi.Chunk{{Delta: "he"}}, err: &durable.ApplicationError{Type: "X", Message: "secret"}}
	resp, body := callLLM(t, m, nil, nil, "POST", "/chat/completions", `{`+hello+`,"stream":true}`)
	if resp.StatusCode != 200 || !strings.Contains(body, `data: {"error":{`) || strings.Contains(body, "[DONE]") || strings.Contains(body, "secret") {
		t.Fatalf("%d %s", resp.StatusCode, body)
	}
}

func TestASilentModelKeepsTheStreamAlive(t *testing.T) {
	m := &fakeAppModels{wait: 100 * time.Millisecond, reply: modelsapi.Reply{ToolCalls: []modelsapi.ToolCall{{ID: "c", Name: "f", Arguments: `{"a":`}}, FinishReason: "length"}}
	_, body := callLLM(t, m, nil, nil, "POST", "/chat/completions", `{`+hello+`,"stream":true}`)
	if !strings.HasPrefix(body, "data: ") || strings.Count(body, `"role":"assistant"`) != 1 || !strings.Contains(body, ": ping\n\n") || !strings.HasSuffix(body, "[DONE]\n\n") {
		t.Fatal(body)
	}
	if !strings.Contains(body, `"finish_reason":"length"`) {
		t.Fatalf("cut-off arguments read as whole:\n%s", body)
	}
	m = &fakeAppModels{wait: 100 * time.Millisecond, err: service.ErrNoUsage}
	if _, body := callLLM(t, m, nil, nil, "POST", "/chat/completions", `{`+hello+`,"stream":true}`); !strings.Contains(body, `"code":"incomplete_answer"`) || strings.Contains(body, "[DONE]") {
		t.Fatal(body)
	}
}

func TestAppModelsAreListed(t *testing.T) {
	_, body := callLLM(t, &fakeAppModels{}, nil, nil, "GET", "/models", "")
	if !strings.Contains(body, `"id":"i1"`) || !strings.Contains(body, `"model":"kimi-k2.6"`) || !strings.Contains(body, `"object":"list"`) {
		t.Fatal(body)
	}
}
