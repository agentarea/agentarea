package api

import "testing"

func TestSiteIcon(t *testing.T) {
	for in, want := range map[string]string{
		"https://mcp.notion.com/mcp":              "https://notion.com/favicon.ico",
		"https://api.stripe.com":                  "https://stripe.com/favicon.ico",
		"https://api.com/x":                       "https://api.com/favicon.ico",
		"https://acme.example:8443/s/token":       "https://acme.example/favicon.ico",
		"http://10.0.0.7/mcp":                     "",
		"http://gateway:8080":                     "",
		"http://mcp.agentarea.svc.cluster.local/": "",
		"": "",
	} {
		if got := SiteIcon(in); got != want {
			t.Errorf("SiteIcon(%q) = %q, want %q", in, got, want)
		}
	}
}
