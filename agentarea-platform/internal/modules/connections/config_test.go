package connections

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/config"
)

func TestParseOAuthAppsInstallURL(t *testing.T) {
	const base = `"issuer":"https://gh","client_id":"c","client_secret":"s","authorization_endpoint":"https://gh/a","token_endpoint":"https://gh/t"`
	apps, err := parseOAuthApps(`[{` + base + `,"install_url":"https://github.com/apps/x/installations/new"}]`)
	if err != nil || apps[0].InstallURL != "https://github.com/apps/x/installations/new" {
		t.Fatalf("apps %+v err %v", apps, err)
	}
	if apps, err := parseOAuthApps(`[{` + base + `}]`); err != nil || apps[0].InstallURL != "" {
		t.Fatalf("without install_url: %+v %v", apps, err)
	}
	for _, bad := range []string{"http://github.com/apps/x/installations/new", "github.com/apps/x", "https://"} {
		if _, err := parseOAuthApps(`[{` + base + `,"install_url":"` + bad + `"}]`); err == nil {
			t.Fatalf("install_url %q accepted", bad)
		}
	}
}

func testPEM(t *testing.T, pkcs8 bool) string {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	if pkcs8 {
		der, err := x509.MarshalPKCS8PrivateKey(k)
		if err != nil {
			t.Fatal(err)
		}
		return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(k)}))
}

func TestParseOAuthAppsInstallationTokens(t *testing.T) {
	const base = `"issuer":"https://gh","client_id":"c","client_secret":"s","authorization_endpoint":"https://gh/a","token_endpoint":"https://gh/t"`
	key := func(pemText string) string { b, _ := json.Marshal(pemText); return string(b) }
	for _, pkcs8 := range []bool{false, true} {
		for _, id := range []string{`123`, `"123"`} {
			apps, err := parseOAuthApps(`[{` + base + `,"app_id":` + id + `,"private_key":` + key(testPEM(t, pkcs8)) + `,"api_url":"https://api.gh/"}]`)
			if err != nil {
				t.Fatalf("pkcs8=%v app_id %s: %v", pkcs8, id, err)
			}
			a := apps[0]
			if !a.MintsInstallationTokens() || a.AppID != "123" || a.APIURL != "https://api.gh" {
				t.Fatalf("app_id %q api_url %q key set %v", a.AppID, a.APIURL, a.InstallationKey != nil)
			}
		}
	}
	if apps, err := parseOAuthApps(`[{` + base + `}]`); err != nil || apps[0].MintsInstallationTokens() {
		t.Fatalf("without the fields: err %v", err)
	}
	good := key(testPEM(t, false))
	bad := map[string]string{
		"app_id only":        `,"app_id":1`,
		"no api_url":         `,"app_id":1,"private_key":` + good,
		"no private_key":     `,"app_id":1,"api_url":"https://api.gh"`,
		"no app_id":          `,"private_key":` + good + `,"api_url":"https://api.gh"`,
		"bad pem":            `,"app_id":1,"private_key":"not a key","api_url":"https://api.gh"`,
		"pem not a key":      `,"app_id":1,"private_key":` + key(string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte{1, 2, 3}}))) + `,"api_url":"https://api.gh"`,
		"http api_url":       `,"app_id":1,"private_key":` + good + `,"api_url":"http://api.gh"`,
		"app_id not integer": `,"app_id":1.5,"private_key":` + good + `,"api_url":"https://api.gh"`,
		"app_id zero":        `,"app_id":0,"private_key":` + good + `,"api_url":"https://api.gh"`,
	}
	for name, extra := range bad {
		_, err := parseOAuthApps(`[{` + base + extra + `}]`)
		if err == nil {
			t.Fatalf("%s accepted", name)
		}
		if strings.Contains(err.Error(), "BEGIN") || strings.Contains(err.Error(), "not a key") {
			t.Fatalf("%s: error echoes the key: %v", name, err)
		}
	}
}

func TestMCPURLIsAnOrigin(t *testing.T) {
	for v, want := range map[string]string{"": "", "https://mcp.example.com": "https://mcp.example.com", "https://mcp.example.com/": "https://mcp.example.com"} {
		l := config.FromMap(map[string]string{"AGENTAREA_MCP_URL": v})
		if got := LoadConfig(l).MCPURL; got != want || l.Err() != nil {
			t.Errorf("%q: %q, %v", v, got, l.Err())
		}
	}
	for _, bad := range []string{"mcp.example.com", "ftp://mcp.example.com", "https://", "https://mcp.example.com/mcp", "https://mcp.example.com?a=b", "https://u@mcp.example.com"} {
		l := config.FromMap(map[string]string{"AGENTAREA_MCP_URL": bad})
		LoadConfig(l)
		if err := l.Err(); err == nil || !strings.Contains(err.Error(), "AGENTAREA_MCP_URL") {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

func TestConnectHostsAreOnePerWorkspace(t *testing.T) {
	const ws = "0b1f7c1e-3a55-4d5e-9c43-0d6f1f1b7a10"
	l := config.FromMap(map[string]string{"AGENTAREA_MCP_CONNECT_HOSTS": `{"` + ws + `":"connect.example.com"}`})
	if got := LoadConfig(l).ConnectHosts; l.Err() != nil || len(got) != 1 || got[ws] != "connect.example.com" {
		t.Fatalf("%v, %v", got, l.Err())
	}
	for _, unset := range []string{"", "{}"} {
		l := config.FromMap(map[string]string{"AGENTAREA_MCP_CONNECT_HOSTS": unset})
		if got := LoadConfig(l).ConnectHosts; l.Err() != nil || len(got) != 0 {
			t.Errorf("%q: %v, %v", unset, got, l.Err())
		}
	}
	for _, bad := range []string{
		`connect.example.com`, `["connect.example.com"]`, `{"acme":"connect.example.com"}`,
		`{"` + ws + `":"https://connect.example.com"}`, `{"` + ws + `":"connect.example.com/x"}`, `{"` + ws + `":"connect.example.com:8443"}`,
		`{"` + ws + `":"Connect.example.com"}`, `{"` + ws + `":"u@example.com"}`, `{"` + ws + `":"localhost"}`, `{"` + ws + `":""}`,
		`{"` + ws + `":"connect.example.com","1b1f7c1e-3a55-4d5e-9c43-0d6f1f1b7a10":"connect.example.com"}`,
	} {
		l := config.FromMap(map[string]string{"AGENTAREA_MCP_CONNECT_HOSTS": bad})
		LoadConfig(l)
		if err := l.Err(); err == nil || !strings.Contains(err.Error(), "AGENTAREA_MCP_CONNECT_HOSTS") {
			t.Errorf("%s: %v", bad, err)
		}
	}
}
