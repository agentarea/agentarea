package mcpclient

import (
	"bytes"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"testing"
)

func TestHandlerTransportReportsAProxiedBodyCutOffUpstream(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "half")
		_ = http.NewResponseController(w).Flush()
		panic(http.ErrAbortHandler)
	}))
	defer upstream.Close()
	target, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	var logged bytes.Buffer
	proxy := &httputil.ReverseProxy{
		Rewrite:       func(r *httputil.ProxyRequest) { r.SetURL(target) },
		FlushInterval: -1,
		ErrorLog:      log.New(&logged, "", 0),
	}
	req, err := http.NewRequest(http.MethodGet, "http://mcp-gateway.internal/mcp", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := HandlerTransport(proxy).RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if string(body) != "half" || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("read %q, %v; want the half that arrived and an unexpected EOF", body, err)
	}
	if bytes.Contains(logged.Bytes(), []byte("suppressing panic")) {
		t.Fatalf("the proxy ran as if in a test: %s", logged.String())
	}
}
