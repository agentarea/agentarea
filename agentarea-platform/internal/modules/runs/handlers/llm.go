package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	modelsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/models/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/service"
)

// AppModels calls the workspace's models for apps.
type AppModels interface {
	AppModels(ctx context.Context, ws scope.Workspace) ([]modelsapi.InstanceName, error)
	AppModel(ctx context.Context, ws scope.Workspace, ref string) (modelsapi.InstanceName, error)
	CallModel(ctx context.Context, ws scope.Workspace, who api.ModelCallFor, in service.AppCall) (modelsapi.Reply, error)
}

// LLM serves the workspace's models in the OpenAI chat format, so an app uses
// any OpenAI client with its base URL set to /v1/workspaces/{workspace}/llm.
type LLM struct {
	models AppModels
	rate   httpx.RateLimiter
	log    *slog.Logger
	now    func() time.Time
	// heartbeat is how long a stream may be silent before a comment keeps its connection.
	heartbeat time.Duration
}

// NewLLM builds the server; a nil rate limits nobody.
func NewLLM(m AppModels, rate httpx.RateLimiter, log *slog.Logger) *LLM {
	return &LLM{models: m, rate: rate, log: log, now: time.Now, heartbeat: httpx.SSEHeartbeat}
}

// MountLLM registers the routes behind workspace. Every refusal, the edge's
// included, also carries OpenAI's error object, the only one its clients read.
func MountLLM(r chi.Router, errs *httpx.Errors, workspace func(http.Handler) http.Handler, h *LLM) {
	w := r.With(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(httpx.WithErrorShape(r.Context(), openAIError)))
		})
	}, workspace)
	w.Method(http.MethodGet, httpx.WorkspacePrefix+"/llm/models", errs.Handler(h.list))
	w.Method(http.MethodPost, httpx.WorkspacePrefix+"/llm/chat/completions", errs.Handler(h.chat))
}

type llmModel struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	OwnedBy string `json:"owned_by"`
	Name    string `json:"name"`
	Model   string `json:"model"`
}

func (h *LLM) list(w http.ResponseWriter, r *http.Request) error {
	c, ok := authn.CallerFrom(r.Context())
	if !ok {
		return authn.ErrWorkspaceNotSelected
	}
	models, err := h.models.AppModels(r.Context(), c.Workspace)
	if err != nil {
		return err
	}
	out := make([]llmModel, len(models))
	for i, m := range models {
		out[i] = llmModel{ID: m.ID, Object: "model", OwnedBy: "agentarea", Name: m.Name, Model: m.ModelName}
	}
	return writeLLM(w, map[string]any{"object": "list", "data": out})
}

func (h *LLM) chat(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	c, ok := authn.CallerFrom(ctx)
	if !ok {
		return authn.ErrWorkspaceNotSelected
	}
	key := ""
	if c.Credential != nil && c.Credential.Kind == authn.KindAPIKey {
		key = c.Credential.KeyID
	}
	if h.rate != nil {
		if err := httpx.EnforceRateLimit(ctx, h.rate, h.log, httpx.LLMScope, httpx.A2AIdentity(r, key, c.UserID), httpx.LLMLimit); err != nil {
			return err
		}
	}
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return err
	}
	req, err := parseChat(raw)
	if err != nil {
		return err
	}
	model, err := h.models.AppModel(ctx, c.Workspace, req.call.Model)
	if err != nil {
		return callProblem(err)
	}
	req.call.Model = model.ID
	answer := chatAnswer{id: "chatcmpl-" + strings.ReplaceAll(uuid.NewString(), "-", ""), created: h.now().Unix(), model: model.ModelName}
	who := api.ModelCallFor{UserID: c.UserID, APIKeyID: key}
	if !req.stream {
		reply, err := h.models.CallModel(ctx, c.Workspace, who, req.call)
		if err != nil {
			return callProblem(err)
		}
		return writeLLM(w, answer.whole(reply))
	}
	out := &chatStream{w: w, r: r, first: answer.chunk(map[string]any{"role": "assistant", "content": ""}, nil)}
	quiet := out.pingEvery(h.heartbeat)
	defer quiet()
	req.call.OnChunk = func(ch modelsapi.Chunk) {
		if ch.Delta == "" {
			return
		}
		field := "content"
		if ch.Thinking {
			field = "reasoning_content"
		}
		out.send(answer.chunk(map[string]any{field: ch.Delta}, nil))
	}
	reply, err := h.models.CallModel(ctx, c.Workspace, who, req.call)
	if err != nil {
		quiet()
		if !out.started() {
			return callProblem(err)
		}
		problem := asProblem(callProblem(err))
		h.log.WarnContext(ctx, "an app's model call failed after its answer began", "code", problem.Code, "status", problem.Status)
		_, body := openAIError(problem)
		out.send(map[string]any{"error": body})
		return nil
	}
	if len(reply.ToolCalls) > 0 {
		out.send(answer.chunk(map[string]any{"tool_calls": toolCallsOut(reply.ToolCalls, true)}, nil))
	}
	out.send(answer.chunk(map[string]any{}, finishReason(reply)))
	if req.includeUsage {
		last := answer.chunk(nil, nil)
		last["choices"], last["usage"] = []any{}, usageOut(reply.Usage)
		out.send(last)
	}
	out.write([]byte("data: [DONE]\n\n"))
	return nil
}

// chatStream answers as server-sent events. It begins with the first frame, or
// with a ping when the model is silent for long, so a call refused before either
// is an ordinary error status. A client that left fails the writes, which end
// nothing: the call runs on to be charged.
type chatStream struct {
	w     http.ResponseWriter
	r     *http.Request
	first map[string]any

	mu   sync.Mutex
	sse  *httpx.SSE
	gone bool
	last time.Time
}

func (s *chatStream) started() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sse != nil || s.gone
}

func (s *chatStream) send(v map[string]any) {
	raw, err := encodeLLM(v)
	if err != nil {
		raw = []byte(`{"error":{"message":"Internal Server Error","type":"api_error"}}`)
	}
	s.write(sseData(raw))
}

func sseData(raw []byte) []byte { return append(append([]byte("data: "), raw...), '\n', '\n') }

func (s *chatStream) write(frame []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.put(frame)
}

// put writes frame under mu, opening the stream before the first one.
func (s *chatStream) put(frame []byte) {
	if s.gone {
		return
	}
	if s.sse == nil {
		sse, err := httpx.StartSSE(s.w, s.r)
		if err != nil {
			s.gone = true
			return
		}
		s.sse = sse
		if raw, err := encodeLLM(s.first); err == nil {
			frame = append(sseData(raw), frame...)
		}
	}
	s.last = time.Now()
	s.gone = s.sse.Write(frame) != nil
}

// pingEvery keeps the connection of a silent model alive until the returned
// function is called, after which nothing is written behind the handler's back.
func (s *chatStream) pingEvery(interval time.Duration) func() {
	done, ended := make(chan struct{}), make(chan struct{})
	s.last = time.Now()
	go func() {
		defer close(ended)
		tick := time.NewTicker(interval)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
				s.mu.Lock()
				if time.Since(s.last) >= interval {
					s.put([]byte(httpx.SSEPing))
				}
				s.mu.Unlock()
			}
		}
	}()
	return sync.OnceFunc(func() { close(done); <-ended })
}

type chatAnswer struct {
	id      string
	created int64
	model   string
}

func (a chatAnswer) chunk(delta map[string]any, finish any) map[string]any {
	return map[string]any{"id": a.id, "object": "chat.completion.chunk", "created": a.created, "model": a.model,
		"choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": finish}}}
}

func (a chatAnswer) whole(r modelsapi.Reply) map[string]any {
	msg := map[string]any{"role": "assistant", "content": r.Content, "refusal": nil}
	if r.Thinking != "" {
		msg["reasoning_content"] = r.Thinking
	}
	if len(r.ToolCalls) > 0 {
		msg["tool_calls"] = toolCallsOut(r.ToolCalls, false)
		if r.Content == "" {
			msg["content"] = nil
		}
	}
	return map[string]any{"id": a.id, "object": "chat.completion", "created": a.created, "model": a.model, "usage": usageOut(r.Usage),
		"choices": []any{map[string]any{"index": 0, "message": msg, "finish_reason": finishReason(r), "logprobs": nil}}}
}

func finishReason(r modelsapi.Reply) string {
	if r.FinishReason != "" && r.FinishReason != "stop" {
		return r.FinishReason // "length" says the arguments may be cut off
	}
	if len(r.ToolCalls) > 0 {
		return "tool_calls"
	}
	return "stop"
}

func toolCallsOut(calls []modelsapi.ToolCall, indexed bool) []map[string]any {
	out := make([]map[string]any, len(calls))
	for i, c := range calls {
		out[i] = map[string]any{"id": c.ID, "type": "function", "function": map[string]any{"name": c.Name, "arguments": c.Arguments}}
		if indexed {
			out[i]["index"] = i
		}
	}
	return out
}

func usageOut(u modelsapi.Usage) map[string]any {
	return map[string]any{"prompt_tokens": u.Prompt, "completion_tokens": u.Completion, "total_tokens": u.Total,
		"prompt_tokens_details": map[string]any{"cached_tokens": u.CachedPrompt}}
}

func encodeLLM(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	err := enc.Encode(v)
	return bytes.TrimRight(b.Bytes(), "\n"), err
}

func writeLLM(w http.ResponseWriter, v any) error {
	raw, err := encodeLLM(v)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json")
	_, err = w.Write(raw)
	return err
}

func asProblem(err error) *httpx.Error {
	if e, ok := errors.AsType[*httpx.Error](err); ok {
		return e
	}
	return httpx.NewError(http.StatusInternalServerError, httpx.CodeInternal, "Internal Server Error")
}
