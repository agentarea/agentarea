package handlers

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestConnectLinkRoutesNeedNoSessionButALink(t *testing.T) {
	s, kv, _ := oauthHarness(t, false)
	kv["connect_session:good"] = `{"app_name":"Channels","connection_name":"YouTube","icon_url":"","scopes":["upload"],"client_id":"cid",` +
		`"connection_id":"` + uuid.NewString() + `","workspace_id":"w","workspace_slug":"acme",` +
		`"profile":{"AuthorizationEndpoint":"https://accounts.test/auth"}}`
	for _, c := range []struct {
		method, path, body string
		status             int
		want               string
	}{
		{"GET", "/v1/connect/good", "", 200, `{"app_name":"Channels","connection_name":"YouTube","icon_url":null,"own_address":false}`},
		{"GET", "/v1/connect/good?host=app.example", "", 200, `"own_address":false`},
		{"GET", "/v1/connect/made-up", "", 404, "This link has expired or was already used."},
		{"POST", "/v1/connect/made-up/start", "", 404, "This link has expired or was already used."},
		{"POST", "/v1/connect/good/start", "", 200, `"authorize_url":"https://accounts.test/auth?response_type=code\u0026client_id=cid`},
		{"POST", "/v1/connect/finish", `{"token":"x"}`, 422, `"loc":["body","browser_secret"]`},
		{"POST", "/v1/connect/finish", `{"token":"x","browser_secret":"y"}`, 404, "This link has expired or was already used."},
	} {
		resp, body := rawCall(t, s, c.method, c.path, c.body)
		if resp.StatusCode != c.status || !strings.Contains(strings.ReplaceAll(body, "&", `\u0026`), c.want) {
			t.Errorf("%s %s: %d %s", c.method, c.path, resp.StatusCode, body)
		}
	}
}
