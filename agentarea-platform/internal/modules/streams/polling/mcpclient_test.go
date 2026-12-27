package polling

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type seen struct {
	path    string
	headers http.Header
	body    map[string]any
}

func gateway(t *testing.T, answer func(w http.ResponseWriter, frame map[string]any)) (*MCPClient, *[]seen) {
	t.Helper()
	var got []seen
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var frame map[string]any
		if err := json.Unmarshal(raw, &frame); err != nil {
			t.Fatalf("request is not JSON: %v", err)
		}
		got = append(got, seen{path: r.URL.Path, headers: r.Header.Clone(), body: frame})
		answer(w, frame)
	}))
	t.Cleanup(srv.Close)
	return NewMCPClient(srv.URL+"/", "gateway-secret", http.DefaultTransport), &got
}

func rpcResult(w http.ResponseWriter, frame map[string]any, result string) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%v,"result":%s}`, frame["id"], result)
}

func TestPollIsAStatelessRequestThroughTheGateway(t *testing.T) {
	client, got := gateway(t, func(w http.ResponseWriter, frame map[string]any) {
		rpcResult(w, frame, `{"resultType":"complete","events":[{"eventId":"e1","name":"ticket.created","timestamp":"2026-10-19T10:00:00Z","data":{"n":1}}],"cursor":"7","truncated":false,"hasMore":false,"nextPollMs":2000}`)
	})
	out, err := client.Poll(context.Background(), "inst-1", MCPPollRequest{Name: "ticket.created", Arguments: map[string]any{"queue": "q"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Events) != 1 || out.Cursor == nil || *out.Cursor != "7" || out.NextPollMs != 2000 {
		t.Fatalf("result %+v", out)
	}
	req := requestsFor(*got, "events/poll")[0]
	if req.path != "/mcp/inst-1/mcp" {
		t.Fatalf("path %s", req.path)
	}
	for header, want := range map[string]string{
		"X-AgentArea-Manager-Authorization": "Bearer gateway-secret",
		"Mcp-Method":                        "events/poll",
		"Mcp-Name":                          "ticket.created",
		"MCP-Protocol-Version":              "2026-07-28",
	} {
		if req.headers.Get(header) != want {
			t.Fatalf("%s = %q", header, req.headers.Get(header))
		}
	}
	params := req.body["params"].(map[string]any)
	if params["cursor"] != nil || params["name"] != "ticket.created" {
		t.Fatalf("params %v", params)
	}
	meta := params["_meta"].(map[string]any)
	if meta["io.modelcontextprotocol/protocolVersion"] != "2026-07-28" {
		t.Fatalf("meta %v", meta)
	}
}

func TestAnAnswerOnAnEventStreamIsRead(t *testing.T) {
	client, _ := gateway(t, func(w http.ResponseWriter, frame map[string]any) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintf(w, "event: message\ndata: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/message\",\"params\":{}}\n\n")
		_, _ = fmt.Fprintf(w, "event: message\ndata: {\"jsonrpc\":\"2.0\",\"id\":%v,\"result\":{\"events\":[],\"cursor\":\"9\"}}\n\n", frame["id"])
	})
	out, err := client.Poll(context.Background(), "i", MCPPollRequest{Name: "n", Arguments: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	if out.Cursor == nil || *out.Cursor != "9" {
		t.Fatalf("cursor %v", out.Cursor)
	}
}

func TestAServerErrorIsAnRPCError(t *testing.T) {
	client, _ := gateway(t, func(w http.ResponseWriter, frame map[string]any) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%v,"error":{"code":-32023,"message":"NotFound","data":{"kind":"event"}}}`, frame["id"])
	})
	_, err := client.Poll(context.Background(), "i", MCPPollRequest{Name: "gone", Arguments: map[string]any{}})
	var rpc *RPCError
	if !errors.As(err, &rpc) || rpc.Code != CodeNotFound {
		t.Fatalf("error %v", err)
	}
}

func TestAGatewayRefusalNamesItsStatus(t *testing.T) {
	client, _ := gateway(t, func(w http.ResponseWriter, _ map[string]any) {
		http.Error(w, "MCP instance authenticates through an auth config", http.StatusConflict)
	})
	_, err := client.Poll(context.Background(), "i", MCPPollRequest{Name: "n", Arguments: map[string]any{}})
	if err == nil || !strings.Contains(err.Error(), "HTTP 409") || !strings.Contains(err.Error(), "auth config") {
		t.Fatalf("error %v", err)
	}
}

func TestSubscribeSendsTheWebhookDeliveryAndReadsTheGrant(t *testing.T) {
	client, got := gateway(t, func(w http.ResponseWriter, frame map[string]any) {
		rpcResult(w, frame, `{"resultType":"complete","id":"sub_1","refreshBefore":"2026-10-19T11:00:00.123456Z","cursor":"c0","truncated":false}`)
	})
	cursor := "c-prev"
	out, err := client.Subscribe(context.Background(), "i", SubscribeRequest{
		Name: "ticket.created", Arguments: map[string]any{"queue": "q"},
		Delivery: Delivery{URL: "https://api.example/webhooks/w1", Secret: "whsec_x"},
		Cursor:   &cursor, TTLMs: 3600000,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != "sub_1" || out.RefreshBefore == nil || out.RefreshBefore.Minute() != 0 || *out.Cursor != "c0" {
		t.Fatalf("grant %+v", out)
	}
	params := requestsFor(*got, "events/subscribe")[0].body["params"].(map[string]any)
	delivery := params["delivery"].(map[string]any)
	if delivery["mode"] != "webhook" || delivery["url"] != "https://api.example/webhooks/w1" || delivery["secret"] != "whsec_x" { // pragma: allowlist secret
		t.Fatalf("delivery %v", delivery)
	}
	if params["cursor"] != "c-prev" || params["ttlMs"] != float64(3600000) {
		t.Fatalf("params %v", params)
	}
}

func TestUnsubscribeNamesTheKeyWithoutTheSecret(t *testing.T) {
	client, got := gateway(t, func(w http.ResponseWriter, frame map[string]any) {
		rpcResult(w, frame, `{"resultType":"complete"}`)
	})
	err := client.Unsubscribe(context.Background(), "i", UnsubscribeRequest{
		Name: "ticket.created", Arguments: map[string]any{},
		Delivery: Delivery{URL: "https://api.example/webhooks/w1", Secret: "whsec_x", Mode: "webhook"},
	})
	if err != nil {
		t.Fatal(err)
	}
	delivery := (*got)[0].body["params"].(map[string]any)["delivery"].(map[string]any)
	if len(delivery) != 1 || delivery["url"] != "https://api.example/webhooks/w1" {
		t.Fatalf("delivery %v", delivery)
	}
	if (*got)[0].headers.Get("Mcp-Method") != "events/unsubscribe" {
		t.Fatal("method header")
	}
}

func requestsFor(got []seen, method string) []seen {
	var out []seen
	for _, s := range got {
		if s.headers.Get("Mcp-Method") == method {
			out = append(out, s)
		}
	}
	return out
}

func TestEventArgumentsBoundToHeadersAreSentAsMcpParam(t *testing.T) {
	client, got := gateway(t, func(w http.ResponseWriter, frame map[string]any) {
		switch frame["method"] {
		case "events/list":
			rpcResult(w, frame, `{"resultType":"complete","events":[{"name":"repo.push","delivery":["poll","webhook"],"inputSchema":{"type":"object","properties":{
				"repo":{"type":"string","x-mcp-header":"Repo"},
				"org":{"type":"object","properties":{"id":{"type":"integer","x-mcp-header":"Org-Id"}}},
				"branch":{"type":"string"}}}}]}`)
		case "events/subscribe":
			rpcResult(w, frame, `{"resultType":"complete","id":"sub_1","cursor":"c0","truncated":false}`)
		case "events/unsubscribe":
			rpcResult(w, frame, `{"resultType":"complete"}`)
		default:
			rpcResult(w, frame, `{"resultType":"complete","events":[],"cursor":"1","truncated":false,"hasMore":false}`)
		}
	})
	args := map[string]any{"repo": "octo/hello", "org": map[string]any{"id": 7}, "branch": "main"}
	ctx := context.Background()
	if _, err := client.Poll(ctx, "i", MCPPollRequest{Name: "repo.push", Arguments: args}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Subscribe(ctx, "i", SubscribeRequest{Name: "repo.push", Arguments: args, Delivery: Delivery{URL: "https://api.example/w"}}); err != nil {
		t.Fatal(err)
	}
	if err := client.Unsubscribe(ctx, "i", UnsubscribeRequest{Name: "repo.push", Arguments: args, Delivery: Delivery{URL: "https://api.example/w"}}); err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{"events/poll", "events/subscribe", "events/unsubscribe"} {
		reqs := requestsFor(*got, method)
		if len(reqs) != 1 {
			t.Fatalf("%s sent %d times", method, len(reqs))
		}
		h := reqs[0].headers
		if h.Get("Mcp-Param-Repo") != "octo/hello" || h.Get("Mcp-Param-Org-Id") != "7" {
			t.Fatalf("%s headers: Repo=%q Org-Id=%q", method, h.Get("Mcp-Param-Repo"), h.Get("Mcp-Param-Org-Id"))
		}
		if h.Get("Mcp-Param-Branch") != "" {
			t.Fatalf("%s sent a header for an unannotated argument", method)
		}
	}
	if n := len(requestsFor(*got, "events/list")); n != 1 {
		t.Fatalf("events/list sent %d times, want 1 (cached)", n)
	}
}

func headerMismatch(w http.ResponseWriter, frame map[string]any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	_, _ = fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%v,"error":{"code":-32020,"message":"HeaderMismatch"}}`, frame["id"])
}

func TestARefusedKeptSchemaIsListedAgain(t *testing.T) {
	header := "Repo"
	var got *[]seen
	client, got := gateway(t, func(w http.ResponseWriter, frame map[string]any) {
		sent := (*got)[len(*got)-1].headers
		switch {
		case frame["method"] == "events/list":
			rpcResult(w, frame, `{"events":[{"name":"push","inputSchema":{"properties":{"repo":{"x-mcp-header":"`+header+`"}}}}]}`)
		case sent.Get("Mcp-Param-"+header) == "":
			headerMismatch(w, frame)
		default:
			rpcResult(w, frame, `{"events":[],"cursor":"1"}`)
		}
	})
	req := MCPPollRequest{Name: "push", Arguments: map[string]any{"repo": "a"}}
	for _, name := range []string{"Repo", "Repository"} {
		header = name
		if _, err := client.Poll(context.Background(), "i", req); err != nil {
			t.Fatalf("poll with the server asking for Mcp-Param-%s: %v", name, err)
		}
	}
	if lists, polls := len(requestsFor(*got, "events/list")), len(requestsFor(*got, "events/poll")); lists != 2 || polls != 3 {
		t.Fatalf("%d events/list and %d events/poll, want 2 and 3", lists, polls)
	}
}

func TestAServerThatKeepsRefusingIsAskedOnce(t *testing.T) {
	client, got := gateway(t, func(w http.ResponseWriter, frame map[string]any) {
		if frame["method"] == "events/list" {
			rpcResult(w, frame, `{"events":[{"name":"push"}]}`)
			return
		}
		headerMismatch(w, frame)
	})
	_, err := client.Poll(context.Background(), "i", MCPPollRequest{Name: "push", Arguments: map[string]any{"repo": "a"}})
	var rpc *RPCError
	if !errors.As(err, &rpc) || rpc.Code != -32020 {
		t.Fatalf("err = %v, want the server's HeaderMismatch", err)
	}
	if n := len(requestsFor(*got, "events/poll")); n != 1 {
		t.Fatalf("%d polls with a schema just listed, want 1", n)
	}
}

func TestAFailedEventListFailsTheRequest(t *testing.T) {
	client, got := gateway(t, func(w http.ResponseWriter, _ map[string]any) { http.Error(w, "down", http.StatusBadGateway) })
	_, err := client.Poll(context.Background(), "i", MCPPollRequest{Name: "push", Arguments: map[string]any{"repo": "a"}})
	if err == nil || !strings.Contains(err.Error(), "events/list") {
		t.Fatalf("err = %v, want it to name events/list", err)
	}
	if n := len(requestsFor(*got, "events/poll")); n != 0 {
		t.Fatalf("polled %d times without the headers the server may require", n)
	}
}
