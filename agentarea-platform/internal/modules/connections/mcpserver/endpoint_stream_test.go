package mcpserver

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/mcpserve"
)

type slowBackend struct{ took time.Duration }

func (b slowBackend) ListTools(context.Context) ([]Tool, error) { return nil, nil }

func (b slowBackend) CallTool(ctx context.Context, name string, _ json.RawMessage) (any, error) {
	select {
	case <-time.After(b.took):
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return mcpserve.Result{Content: []mcpserve.Content{{Type: "text", Text: "done " + name}}}, nil
}

func callSlowly(t *testing.T, took time.Duration, accept string) *http.Response {
	t.Helper()
	e := &Endpoint{Backend: func(*http.Request) (Backend, error) { return slowBackend{took}, nil },
		StreamAfter: 30 * time.Millisecond, KeepAlive: 20 * time.Millisecond}
	srv := httptest.NewServer(e)
	t.Cleanup(srv.Close)
	req, _ := http.NewRequest(http.MethodPost, srv.URL, strings.NewReader(`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"fetch","arguments":{}}}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", accept)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

// A tool call that runs long answers as an event stream that carries
// keepalives until the result, so no proxy on the way closes a silent
// connection; a quick one still answers with plain JSON.
func TestALongToolCallKeepsItsConnectionAlive(t *testing.T) {
	resp := callSlowly(t, 150*time.Millisecond, "application/json, text/event-stream")
	body, _ := io.ReadAll(resp.Body)
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content type %q, body %s", ct, body)
	}
	text := string(body)
	if !strings.Contains(text, ": keepalive\n\n") {
		t.Fatalf("no keepalive in %q", text)
	}
	if !strings.HasSuffix(text, "event: message\ndata: {\"jsonrpc\":\"2.0\",\"id\":7,\"result\":{\"content\":[{\"type\":\"text\",\"text\":\"done fetch\"}]}}\n\n") {
		t.Fatalf("the stream did not end with the result: %q", text)
	}

	quick := callSlowly(t, 0, "application/json, text/event-stream")
	if ct := quick.Header.Get("Content-Type"); ct != "application/json" {
		t.Fatalf("a quick call answered %q", ct)
	}
	jsonOnly := callSlowly(t, 150*time.Millisecond, "application/json")
	if ct := jsonOnly.Header.Get("Content-Type"); ct != "application/json" {
		t.Fatalf("a client that takes no event stream got %q", ct)
	}
}
