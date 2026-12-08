package service

import "testing"

func TestAFolderLinkAddressIsAProtectedResourceAndConsentSeesIt(t *testing.T) {
	for path, want := range map[string]bool{
		"mcp/s/Ab3_-xY9Ab3_-xY9Ab3_-xY9Ab3_-xY9Ab3_-xY9Ab3": true,
		"mcp/s/short":       false,
		"mcp/s/../../admin": false,
	} {
		if IsProtectedResource(path) != want {
			t.Errorf("%s: want %v", path, want)
		}
	}
	r := consentRequest{RequestURL: "https://hydra.test/oauth2/auth?client_id=c&resource=https%3A%2F%2Fapi.test%2Fmcp%2Fs%2Ftok"}
	if got := r.resource(); got != "https://api.test/mcp/s/tok" {
		t.Fatalf("resource %q", got)
	}
	if got := (consentRequest{}).resource(); got != "" {
		t.Fatalf("no request url %q", got)
	}
}
