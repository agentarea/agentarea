package app

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestARoleWithoutTheRuntimeCallsTheManagersGateway(t *testing.T) {
	var path, auth, body string
	manager := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		path, auth, body = r.URL.Path, r.Header.Get("X-AgentArea-Manager-Authorization"), string(b)
		w.Header().Set("X-AgentArea-MCP-Starting", "1")
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer manager.Close()
	g, err := newManagerGateway(manager.URL+"/", "s3cr3t", http.DefaultTransport)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "http://mcp-gateway.internal/mcp/i1/mcp", strings.NewReader(`{"method":"tools/call"}`))
	rec := httptest.NewRecorder()
	g.Gateway().ServeHTTP(rec, req)
	if path != "/mcp/i1/mcp" || auth != "Bearer s3cr3t" || body != `{"method":"tools/call"}` {
		t.Fatalf("manager saw %q %q %q", path, auth, body)
	}
	if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("X-AgentArea-MCP-Starting") != "1" {
		t.Fatalf("answer %d %v", rec.Code, rec.Header())
	}
	if _, err := newManagerGateway("manager", "s", nil); err == nil {
		t.Fatal("a relative URL was taken")
	}
}
