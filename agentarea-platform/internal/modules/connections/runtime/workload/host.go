package workload

import "net/url"

// LoopbackHost is the Host header a call proxied to a workload carries: the
// loopback name on the workload's port. MCP servers guard against DNS
// rebinding by accepting loopback Hosts only, as the Python and TypeScript
// SDKs do by default, and the address the platform reaches a workload at is
// not theirs to be configured with.
func LoopbackHost(target *url.URL) string {
	port := target.Port()
	if port == "" {
		port = "80"
		if target.Scheme == "https" {
			port = "443"
		}
	}
	return "localhost:" + port
}
