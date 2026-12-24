package serve

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
)

// Everything the assembled edge logs of a request, whichever way it ends.
func TestNoLogLineHoldsAPathThatIsASecret(t *testing.T) {
	var out bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&out, &slog.HandlerOptions{Level: slog.LevelDebug}))
	admitted := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			httpx.NoteActor(r.Context(), httpx.Actor{UserID: "u1"})
			h(w, r)
		}
	}
	ok := func(http.ResponseWriter, *http.Request) {}
	a, err := Assemble(Config{Edge: httpx.Config{MaxBody: 10}}, Options{}, log, Module{Name: "m", Mount: func(rt Routes) error {
		c := rt.Mux.Chi()
		c.Post("/webhooks/{webhook_id}", func(_ http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-Boom") != "" {
				panic("boom")
			}
		})
		c.Get("/v1/folder-links/{token}", admitted(ok))
		c.Get("/v1/workspaces/{workspace}/secrets/{secret_id}", admitted(ok))
		c.Get("/v1/workspaces/{workspace}/files/*", admitted(func(w http.ResponseWriter, r *http.Request) {
			rt.Errors.Write(w, r, httpx.HTTPError(http.StatusNotFound, ""))
		}))
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		method, target, body, header, path string
		status                             float64
	}{
		{method: "POST", target: "/webhooks/HIDDEN", status: 200, path: "/webhooks/{webhook_id}"},
		{method: "GET", target: "/webhooks/HIDDEN", status: 405},
		{method: "HEAD", target: "/webhooks/HIDDEN", status: 405},
		{method: "POST", target: "/webhooks/HIDDEN/", status: 404},
		{method: "POST", target: "/webhooks/HIDDEN?a=%00", status: 422},
		{method: "POST", target: "/webhooks/HIDDEN", body: strings.Repeat("x", 50), status: 413},
		{method: "POST", target: "/webhooks/HIDDEN", header: "X-Boom", status: 500, path: "/webhooks/{webhook_id}"},
		{method: "GET", target: "/v1/folder-links/HIDDEN", status: 200, path: "/v1/folder-links/{token}"},
		{method: "GET", target: "/v1/workspaces/acme/secrets/s1", status: 200, path: "/v1/workspaces/acme/secrets/s1"},
		{method: "GET", target: "/v1/workspaces/acme/files/a/b.txt", status: 404, path: "/v1/workspaces/acme/files/a/b.txt"},
		{method: "GET", target: "/.env", status: 404, path: "/.env"},
	} {
		out.Reset()
		r := httptest.NewRequest(c.method, c.target, strings.NewReader(c.body))
		if c.header != "" {
			r.Header.Set(c.header, "1")
		}
		a.Handler.ServeHTTP(httptest.NewRecorder(), r)
		if strings.Contains(out.String(), "HIDDEN") {
			t.Errorf("%s %s: the secret is in the log:\n%s", c.method, c.target, out.String())
		}
		var line map[string]any
		for l := range strings.Lines(out.String()) {
			var m map[string]any
			if err := json.Unmarshal([]byte(l), &m); err != nil {
				t.Fatal(err)
			}
			if m["msg"] == httpx.LogRequest {
				line = m
			}
		}
		if line["status"] != c.status || c.path != "" && line["path"] != c.path {
			t.Errorf("%s %s: status %v path %v, want %v %q", c.method, c.target, line["status"], line["path"], c.status, c.path)
		}
	}
}
