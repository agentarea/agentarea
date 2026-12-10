package mcpclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/netguard"
)

type rpcReq struct {
	ID     *int64         `json:"id"`
	Method string         `json:"method"`
	Params map[string]any `json:"params"`
}

// fakeServer is a streamable-HTTP MCP server; modern answers server/discover.
type fakeServer struct {
	modern bool
	auth   string
	// readyAt holds every request until then, as a workload still starting does.
	readyAt   time.Time
	pages     int
	toolDelay time.Duration
	// links: the server has resources, and its tool answers with links to them.
	links bool

	mu      sync.Mutex
	methods []string
	deleted bool
	headers []http.Header
}

func (f *fakeServer) seen() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.methods...)
}

func reply(w http.ResponseWriter, id *int64, result any, rpcErr map[string]any) {
	m := map[string]any{"jsonrpc": "2.0", "id": id}
	if rpcErr != nil {
		m["error"] = rpcErr
	} else {
		m["result"] = result
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(m)
}

func (f *fakeServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if f.auth != "" {
		w.Header().Set("WWW-Authenticate", f.auth)
		w.WriteHeader(http.StatusForbidden)
		return
	}
	if r.Method == http.MethodDelete {
		f.mu.Lock()
		f.deleted = r.Header.Get("Mcp-Session-Id") == "s1"
		f.mu.Unlock()
		return
	}
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if wait := time.Until(f.readyAt); wait > 0 {
		select {
		case <-time.After(wait):
		case <-r.Context().Done():
			return
		}
	}
	var req rpcReq
	_ = json.NewDecoder(r.Body).Decode(&req)
	f.mu.Lock()
	f.methods = append(f.methods, req.Method)
	f.headers = append(f.headers, r.Header.Clone())
	f.mu.Unlock()
	if req.ID == nil {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	switch req.Method {
	case "server/discover":
		if meta, _ := req.Params["_meta"].(map[string]any); meta["io.modelcontextprotocol/clientInfo"] == nil {
			reply(w, req.ID, nil, map[string]any{"code": -32602, "message": "Invalid request parameters"})
			return
		}
		if !f.modern {
			reply(w, req.ID, nil, map[string]any{"code": CodeMethodNotFound, "message": "Method not found"})
			return
		}
		reply(w, req.ID, map[string]any{"supportedVersions": []string{ModernVersion},
			"capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]any{"name": "fake"}}, nil)
	case "initialize":
		if info, _ := req.Params["clientInfo"].(map[string]any); info["name"] == nil {
			reply(w, req.ID, nil, map[string]any{"code": -32602, "message": "Invalid request parameters"})
			return
		}
		w.Header().Set("Mcp-Session-Id", "s1")
		caps := map[string]any{"tools": map[string]any{}}
		if f.links {
			caps["resources"] = map[string]any{}
		}
		reply(w, req.ID, map[string]any{"protocolVersion": HandshakeVersion,
			"capabilities": caps, "serverInfo": map[string]any{"name": "fake"}}, nil)
	case "resources/read":
		if req.Params["uri"] != "file:///media/a.pdf" {
			reply(w, req.ID, nil, map[string]any{"code": -32002, "message": "Resource not found"})
			return
		}
		reply(w, req.ID, map[string]any{"contents": []any{map[string]any{
			"uri": "file:///media/a.pdf", "mimeType": "application/pdf", "blob": "JVBERg=="}}}, nil)
	case "tools/list":
		page := 0
		if c, ok := req.Params["cursor"].(string); ok {
			_, _ = fmt.Sscanf(c, "p%d", &page)
		}
		res := map[string]any{"tools": []any{map[string]any{"name": fmt.Sprintf("t%d", page), "inputSchema": map[string]any{"type": "object"}}}}
		if page+1 < f.pages {
			res["nextCursor"] = fmt.Sprintf("p%d", page+1)
		}
		reply(w, req.ID, res, nil)
	case "tools/call":
		if f.toolDelay > 0 {
			select {
			case <-time.After(f.toolDelay):
			case <-r.Context().Done():
				return
			}
		}
		meta, _ := req.Params["_meta"].(map[string]any)
		token := meta["progressToken"]
		w.Header().Set("Content-Type", "text/event-stream")
		fl, _ := w.(http.Flusher)
		note, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "method": "notifications/progress",
			"params": map[string]any{"progressToken": token, "progress": 1, "total": 2, "message": "half"}})
		_, _ = fmt.Fprintf(w, "event: message\ndata: %s\n\n", note)
		if fl != nil {
			fl.Flush()
		}
		content := []any{map[string]any{"type": "text", "text": "ok"}}
		if f.links {
			content = append(content,
				map[string]any{"type": "resource_link", "uri": "file:///media/a.pdf", "name": "a.pdf", "mimeType": "application/pdf"},
				map[string]any{"type": "resource_link", "uri": "file:///media/gone.pdf", "name": "gone.pdf"})
		}
		res, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": map[string]any{
			"content": content, "structuredContent": map[string]any{"n": 1}}})
		_, _ = fmt.Fprintf(w, "event: message\ndata: %s\n\n", res)
	default:
		reply(w, req.ID, nil, map[string]any{"code": CodeMethodNotFound, "message": "Method not found"})
	}
}

func connect(t *testing.T, url string, rt http.RoundTripper) *Client {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := Connect(ctx, Options{URL: url, Transport: "streamable-http", RoundTripper: rt})
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	return c
}

func TestHandshakeEraListsAllPagesAndEndsTheSession(t *testing.T) {
	f := &fakeServer{pages: 3}
	srv := httptest.NewServer(f)
	defer srv.Close()
	c := connect(t, srv.URL+"/mcp", http.DefaultTransport)
	if c.ProtocolVersion() != HandshakeVersion {
		t.Fatalf("version %q", c.ProtocolVersion())
	}
	tools, err := c.ListTools(context.Background())
	if err != nil || len(tools) != 3 {
		t.Fatalf("tools %v err %v", tools, err)
	}
	c.Close()
	got := f.seen()
	want := []string{"server/discover", "initialize", "notifications/initialized", "tools/list", "tools/list", "tools/list"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("methods %v", got)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.deleted {
		t.Fatal("session not deleted on close")
	}
	if f.headers[3].Get("Mcp-Session-Id") != "s1" {
		t.Fatal("session id not sent after initialize")
	}
}

func TestModernEraSkipsInitializeAndStampsHeaders(t *testing.T) {
	f := &fakeServer{modern: true, pages: 1}
	srv := httptest.NewServer(f)
	defer srv.Close()
	c := connect(t, srv.URL+"/mcp", http.DefaultTransport)
	defer c.Close()
	if c.ProtocolVersion() != ModernVersion {
		t.Fatalf("version %q", c.ProtocolVersion())
	}
	if _, err := c.ListTools(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := f.seen()
	if strings.Join(got, ",") != "server/discover,tools/list" {
		t.Fatalf("methods %v", got)
	}
	f.mu.Lock()
	h := f.headers[1]
	f.mu.Unlock()
	if h.Get("Mcp-Protocol-Version") != ModernVersion || h.Get("Mcp-Method") != "tools/list" {
		t.Fatalf("headers %v", h)
	}
}

func TestVerdictCacheSkipsNegotiation(t *testing.T) {
	f := &fakeServer{modern: true, pages: 1}
	srv := httptest.NewServer(f)
	defer srv.Close()
	v := NewVerdicts(time.Hour)
	for range 2 {
		c, err := Connect(context.Background(), Options{URL: srv.URL + "/mcp", Transport: "streamable-http",
			RoundTripper: http.DefaultTransport, Verdicts: v, VerdictKey: "k"})
		if err != nil {
			t.Fatal(err)
		}
		c.Close()
	}
	n := 0
	for _, m := range f.seen() {
		if m == "server/discover" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("discover sent %d times", n)
	}
}

func TestUnauthorizedCarriesTheChallenge(t *testing.T) {
	f := &fakeServer{auth: `Bearer error="insufficient_scope", scope="https://www.googleapis.com/auth/gmail.readonly"`}
	srv := httptest.NewServer(f)
	defer srv.Close()
	_, err := Connect(context.Background(), Options{URL: srv.URL + "/x", RoundTripper: http.DefaultTransport})
	var un *UnauthorizedError
	if !errors.As(err, &un) {
		t.Fatalf("err %T %v", err, err)
	}
	if un.Status != 403 || !un.InsufficientScope || len(un.RequiredScopes) != 1 {
		t.Fatalf("%+v", un)
	}
	if IsTransient(err) {
		t.Fatal("a refusal is not transient")
	}
}

// legacySSEServer is the 2024-11-05 transport: a GET stream and a POST endpoint.
func legacySSEServer(t *testing.T) *httptest.Server {
	out := make(chan []byte, 16)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /x/sse", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		_, _ = fmt.Fprint(w, "event: endpoint\ndata: /x/messages?sid=1\n\n")
		fl.Flush()
		for {
			select {
			case m := <-out:
				_, _ = fmt.Fprintf(w, "event: message\ndata: %s\n\n", m)
				fl.Flush()
			case <-r.Context().Done():
				return
			}
		}
	})
	mux.HandleFunc("POST /x/messages", func(w http.ResponseWriter, r *http.Request) {
		var req rpcReq
		_ = json.NewDecoder(r.Body).Decode(&req)
		w.WriteHeader(http.StatusAccepted)
		if req.ID == nil {
			return
		}
		var res any
		switch req.Method {
		case "initialize":
			res = map[string]any{"protocolVersion": HandshakeVersion, "capabilities": map[string]any{}, "serverInfo": map[string]any{"name": "old"}}
		case "tools/list":
			res = map[string]any{"tools": []any{map[string]any{"name": "legacy"}}}
		default:
			raw, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": req.ID, "error": map[string]any{"code": CodeMethodNotFound, "message": "nope"}})
			out <- raw
			return
		}
		raw, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": res})
		out <- raw
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestAWorkloadStillStartingIsWaitedForNotSkipped(t *testing.T) {
	f := &fakeServer{pages: 1, readyAt: time.Now().Add(400 * time.Millisecond)}
	srv := httptest.NewServer(f)
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := Connect(ctx, Options{URL: srv.URL + "/mcp", RoundTripper: http.DefaultTransport, DiscoverTimeout: 100 * time.Millisecond})
	if err != nil {
		t.Fatalf("a slow first answer gave up on the server: %v", err)
	}
	defer c.Close()
	if tools, err := c.ListTools(ctx); err != nil || len(tools) != 1 {
		t.Fatalf("tools %v err %v", tools, err)
	}
}

func TestFallsBackToLegacySSE(t *testing.T) {
	srv := legacySSEServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := Connect(ctx, Options{URL: srv.URL + "/x", RoundTripper: http.DefaultTransport})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	tools, err := c.ListTools(ctx)
	if err != nil || len(tools) != 1 || tools[0]["name"] != "legacy" {
		t.Fatalf("tools %v err %v", tools, err)
	}
}

func TestCallToolReportsProgressAndResult(t *testing.T) {
	srv := httptest.NewServer(&fakeServer{pages: 1})
	defer srv.Close()
	c := connect(t, srv.URL+"/mcp", http.DefaultTransport)
	defer c.Close()
	var got []Progress
	res, err := c.CallTool(context.Background(), Call{Name: "t0", Progress: func(p Progress) { got = append(got, p) }})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Progress != 1 || got[0].Total == nil || *got[0].Total != 2 || got[0].Message != "half" {
		t.Fatalf("progress %+v", got)
	}
	if res.Content[0]["text"] != "ok" || res.StructuredContent == nil {
		t.Fatalf("result %+v", res)
	}
}

func TestCallToolTimeoutIsRequestTimeout(t *testing.T) {
	srv := httptest.NewServer(&fakeServer{pages: 1, toolDelay: 2 * time.Second})
	defer srv.Close()
	c := connect(t, srv.URL+"/mcp", http.DefaultTransport)
	defer c.Close()
	_, err := c.CallTool(context.Background(), Call{Name: "t0", Timeout: 100 * time.Millisecond})
	var rpc *RPCError
	if !errors.As(err, &rpc) || rpc.Code != CodeRequestTimeout || !IsTimeout(err) {
		t.Fatalf("err %v", err)
	}
}

func TestHandlerTransportServesInProcess(t *testing.T) {
	f := &fakeServer{pages: 2}
	c := connect(t, "http://mcp-gateway.internal/mcp/x/mcp", HandlerTransport(f))
	defer c.Close()
	tools, err := c.ListTools(context.Background())
	if err != nil || len(tools) != 2 {
		t.Fatalf("tools %v err %v", tools, err)
	}
	var got []Progress
	if _, err := c.CallTool(context.Background(), Call{Name: "t0", Progress: func(p Progress) { got = append(got, p) }}); err != nil || len(got) != 1 {
		t.Fatalf("call err %v progress %v", err, got)
	}
}

func TestGatewayRetryWaitsForStartAndClassifiesFailure(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		calls++
		n := calls
		mu.Unlock()
		if n == 1 {
			w.Header().Set(StartingHeader, "1")
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write(body)
	})
	rt := GatewayRetry(HandlerTransport(h), 10*time.Second)
	req, _ := http.NewRequest(http.MethodPost, "http://mcp-gateway.internal/mcp/x/mcp", strings.NewReader("payload"))
	resp, err := rt.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if string(got) != "payload" || calls != 2 {
		t.Fatalf("body %q calls %d", got, calls)
	}

	failing := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set(StartFailureHeader, "image pull failed")
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	req, _ = http.NewRequest(http.MethodPost, "http://mcp-gateway.internal/mcp/x/mcp", strings.NewReader("{}"))
	_, err = GatewayRetry(HandlerTransport(failing), time.Second).RoundTrip(req)
	var sf *StartupFailureError
	if !errors.As(err, &sf) || sf.Detail != "image pull failed" {
		t.Fatalf("err %v", err)
	}
}

func TestIsTransient(t *testing.T) {
	cases := []struct {
		err  error
		want bool
	}{
		{&net.OpError{Op: "dial", Err: errors.New("connection refused")}, true},
		{fmt.Errorf("x: %w", context.DeadlineExceeded), true},
		{&net.OpError{Op: "dial", Err: &netguard.BlockedError{}}, false},
		{&RPCError{Code: CodeInternalError}, false},
		{&StartupFailureError{Detail: "x"}, false},
		{&HTTPError{Status: 500}, false},
		{errors.New("other"), false},
	}
	for i, c := range cases {
		if got := IsTransient(c.err); got != c.want {
			t.Errorf("case %d (%v): got %v", i, c.err, got)
		}
	}
}

func TestReadLinksBringsALinkedResourceIntoTheResult(t *testing.T) {
	srv := httptest.NewServer(&fakeServer{links: true})
	defer srv.Close()
	c := connect(t, srv.URL+"/mcp", http.DefaultTransport)
	defer c.Close()
	ctx := context.Background()
	res, err := c.CallTool(ctx, Call{Name: "t0"})
	if err != nil {
		t.Fatal(err)
	}
	c.ReadLinks(ctx, res, nil)
	if len(res.Content) != 3 {
		t.Fatalf("content %+v", res.Content)
	}
	read, _ := res.Content[1]["resource"].(map[string]any)
	if res.Content[1]["type"] != "resource" || read["blob"] != "JVBERg==" || read["uri"] != "file:///media/a.pdf" {
		t.Fatalf("the readable link was not read: %+v", res.Content[1])
	}
	if note, _ := res.Content[2]["text"].(string); !strings.HasPrefix(note, "[resource link file:///media/gone.pdf could not be read: ") {
		t.Fatalf("an unreadable link was not named: %+v", res.Content[2])
	}
	text, files := SplitContent(res.Content)
	if len(files) != 1 || files[0].Name != "a.pdf" || !strings.Contains(text, "could not be read") {
		t.Fatalf("text %q files %+v", text, files)
	}
}

func TestReadLinksLeavesTheLinksOfAServerWithoutResources(t *testing.T) {
	srv := httptest.NewServer(&fakeServer{})
	defer srv.Close()
	c := connect(t, srv.URL+"/mcp", http.DefaultTransport)
	defer c.Close()
	res := &CallResult{Content: []map[string]any{{"type": "resource_link", "uri": "file:///a.pdf"}}}
	c.ReadLinks(context.Background(), res, nil)
	if res.Content[0]["type"] != "resource_link" || len(res.Content) != 1 {
		t.Fatalf("content %+v", res.Content)
	}
}

func TestSplitContentTakesEveryInlineFileOut(t *testing.T) {
	text, files := SplitContent([]map[string]any{
		{"type": "text", "text": "a"},
		{"type": "image", "mimeType": "image/png", "data": "aGk="},
		{"type": "audio", "mimeType": "audio/ogg", "data": "b2dn"},
		{"type": "resource", "resource": map[string]any{"uri": "file:///tmp/telegram/report%20q3.pdf", "mimeType": "application/pdf", "blob": "JVBERg=="}},
		{"type": "resource", "resource": map[string]any{"uri": "note://1", "mimeType": "text/plain", "text": "inline text"}},
		{"type": "text", "text": "b"},
	})
	want := []File{
		{MimeType: "image/png", Data: []byte("hi")},
		{MimeType: "audio/ogg", Data: []byte("ogg")},
		{Name: "report q3.pdf", URI: "file:///tmp/telegram/report%20q3.pdf", MimeType: "application/pdf", Data: []byte("%PDF")},
	}
	if len(files) != len(want) {
		t.Fatalf("files %+v", files)
	}
	for i := range want {
		if files[i].Name != want[i].Name || files[i].URI != want[i].URI || files[i].MimeType != want[i].MimeType || string(files[i].Data) != string(want[i].Data) {
			t.Fatalf("file %d = %+v, want %+v", i+1, files[i], want[i])
		}
	}
	for _, part := range []string{"a", "[file 1: image/png]", "[file 2: audio/ogg]", "[file 3: application/pdf file:///tmp/telegram/report%20q3.pdf]", "inline text", "b"} {
		if !strings.Contains(text, part) {
			t.Fatalf("text %q lacks %q", text, part)
		}
	}
}

func TestSplitContentTakesAFileLinkedByURLWithoutItsBytes(t *testing.T) {
	text, files := SplitContent([]map[string]any{
		{"type": "resource_link", "uri": "http://localhost:8765/media/x/7?sig=1", "name": "Протокол 1.docx", "mimeType": "application/msword"},
		{"type": "resource_link", "uri": "note://kept-as-text"},
	})
	if len(files) != 1 || !files[0].Linked || files[0].Data != nil || files[0].Name != "Протокол 1.docx" ||
		files[0].URI != "http://localhost:8765/media/x/7?sig=1" || files[0].MimeType != "application/msword" {
		t.Fatalf("files %+v", files)
	}
	if !strings.Contains(text, "[file 1: application/msword http://localhost:8765/media/x/7?sig=1]") || !strings.Contains(text, "[resource link note://kept-as-text]") {
		t.Fatalf("text %q", text)
	}
}

func TestSplitContentNamesAFileThatIsNotBase64(t *testing.T) {
	text, files := SplitContent([]map[string]any{
		{"type": "image", "mimeType": "image/png", "data": "not base64!"},
	})
	if len(files) != 0 || !strings.Contains(text, "[file omitted: image/png data is not base64]") {
		t.Fatalf("text %q files %+v", text, files)
	}
}

func TestErrorsLeaveOutTheURLQuery(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	dead := srv.URL
	srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := Connect(ctx, Options{URL: dead + "/mcp?api_key=s3cret", Transport: "streamable-http", // pragma: allowlist secret
		RoundTripper: http.DefaultTransport})
	if err == nil || strings.Contains(err.Error(), "s3cret") {
		t.Fatalf("Connect to a dead server = %v, want an error without the query", err)
	}
	if !IsTransient(err) {
		t.Fatalf("IsTransient(%v) = false, want the dial failure kept", err)
	}
	he := &HTTPError{URL: "https://u:p@mcp.example/sse?token=s3cret#frag", Status: 500}
	if got := he.Error(); strings.Contains(got, "s3cret") || strings.Contains(got, "u:p") ||
		!strings.Contains(got, "https://mcp.example/sse") {
		t.Fatalf("HTTPError.Error() = %q", got)
	}
}

// A modern server binds tool parameters to Mcp-Param headers through the
// tool's x-mcp-header annotations and refuses a call that leaves one out.
func TestModernCallMirrorsAnnotatedArgumentsInHeaders(t *testing.T) {
	schema := map[string]any{"type": "object", "properties": map[string]any{
		"owner": map[string]any{"type": "string", "x-mcp-header": "owner"},
		"repo":  map[string]any{"type": "string", "x-mcp-header": "Repo"},
		"title": map[string]any{"type": "string", "x-mcp-header": "title"},
		"page":  map[string]any{"type": "integer", "x-mcp-header": "page"},
		"draft": map[string]any{"type": "boolean", "x-mcp-header": "draft"},
		"since": map[string]any{"type": "string", "x-mcp-header": "since"},
		"query": map[string]any{"type": "string"},
		"filter": map[string]any{"type": "object", "properties": map[string]any{
			"label": map[string]any{"type": "string", "x-mcp-header": "label"},
		}},
	}}
	args := map[string]any{"owner": "aadocs-comp", "repo": "ctrm", "title": "Отчёт", "page": json.Number("2"),
		"draft": false, "query": "q", "filter": map[string]any{"label": "bug"}}

	for _, modern := range []bool{true, false} {
		f := &fakeServer{modern: modern, pages: 1}
		srv := httptest.NewServer(f)
		c := connect(t, srv.URL+"/mcp", http.DefaultTransport)
		if _, err := c.CallTool(context.Background(), Call{Name: "list_commits", Arguments: args, InputSchema: schema}); err != nil {
			t.Fatal(err)
		}
		c.Close()
		srv.Close()
		f.mu.Lock()
		var h http.Header
		for i, m := range f.methods {
			if m == "tools/call" {
				h = f.headers[i]
			}
		}
		f.mu.Unlock()
		if !modern {
			if h.Get("Mcp-Param-Owner") != "" {
				t.Fatalf("handshake era got param headers: %v", h)
			}
			continue
		}
		want := map[string]string{
			"Mcp-Param-Owner": "aadocs-comp",
			"Mcp-Param-Repo":  "ctrm",
			"Mcp-Param-Title": "=?base64?0J7RgtGH0ZHRgg==?=",
			"Mcp-Param-Page":  "2",
			"Mcp-Param-Draft": "false",
			"Mcp-Param-Label": "bug",
		}
		for k, v := range want {
			if got := h.Get(k); got != v {
				t.Errorf("%s = %q, want %q", k, got, v)
			}
		}
		if _, ok := h["Mcp-Param-Since"]; ok {
			t.Errorf("absent argument sent a header: %v", h)
		}
	}
}
