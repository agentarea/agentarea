package transport

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/models/api"
)

func TestACallNamesTheConversationItsPromptCacheBelongsTo(t *testing.T) {
	var body, session, thread string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		body, session, thread = string(raw), r.Header.Get("session-id"), r.Header.Get("thread-id")
		_, _ = io.WriteString(w, "data: {\"type\":\"response.completed\",\"response\":{\"usage\":{\"input_tokens\":1,\"output_tokens\":1}}}\n\n")
	}))
	t.Cleanup(srv.Close)
	req := Request{Messages: []api.Message{{Role: "user", Content: "hi"}}, CacheKey: "task-1"}
	if _, err := runStream(context.Background(), chatGPTModel(t, srv.URL), req); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, `"prompt_cache_key":"task-1"`) || session != "task-1" || thread != "task-1" {
		t.Fatalf("session=%q thread=%q body=%s", session, thread, body)
	}
	req.CacheKey = ""
	if _, err := runStream(context.Background(), chatGPTModel(t, srv.URL), req); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(body, "prompt_cache_key") || session != "" {
		t.Fatalf("a call of no conversation named one: session=%q body=%s", session, body)
	}
}

func TestCreditsHeldByCallsInFlightAreTriedAgain(t *testing.T) {
	held, _ := Classify(httpErr(402, "This request would exceed your available credits given your current in-flight requests. Retry after in-flight requests settle, or add credits."))
	if !held.Retryable || held.Cause != "rate_limited" {
		t.Fatalf("held = %+v", held)
	}
	empty, _ := Classify(httpErr(402, "This request's maximum cost exceeds your available credits. Add credits, or lower max_tokens or prompt size."))
	if empty.Retryable || empty.Cause != "provider_out_of_credits" {
		t.Fatalf("empty = %+v", empty)
	}
}
