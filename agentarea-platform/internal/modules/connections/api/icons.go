package api

import (
	"net/netip"
	"net/url"
	"strings"
)

// FirstIconSrc is the first icons[].src a server JSON declares, "" for none.
func FirstIconSrc(spec map[string]any) string {
	icons, _ := spec["icons"].([]any)
	for _, i := range icons {
		m, _ := i.(map[string]any)
		if s, _ := m["src"].(string); s != "" {
			return s
		}
	}
	return ""
}

// SiteIcon is the favicon of the site behind a service's public URL, for one
// with no logo of its own: a browser loads it, and shows its own mark when the
// site has none. "" for an address that is no public name.
func SiteIcon(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	if _, err := netip.ParseAddr(host); err == nil || !strings.Contains(host, ".") ||
		strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return ""
	}
	for _, label := range []string{"api.", "www.", "mcp."} {
		if site, ok := strings.CutPrefix(host, label); ok && strings.Contains(site, ".") {
			host = site
			break
		}
	}
	return "https://" + host + "/favicon.ico"
}
