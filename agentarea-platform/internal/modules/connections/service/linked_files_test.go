package service

import "testing"

func TestALinkedFileIsFetchedByTheRouteItsURLNames(t *testing.T) {
	const id = "659b1561-79bf-424d-b707-7897a4304c98"
	gw := gatewayURL(id)
	for _, c := range []struct {
		name      string
		container bool
		endpoint  string
		link      string
		want      string
		route     linkRoute
	}{
		{"a workload's own origin goes through the gateway's file route", true, gw,
			"http://localhost:8765/media/t/7/a.zip?exp=1&sig=x", gatewayBase + "/mcp/" + id + "/files/media/t/7/a.zip?exp=1&sig=x", routeConnection},
		{"any loopback name counts", true, gw, "http://127.0.0.1:8765/f", gatewayBase + "/mcp/" + id + "/files/f", routeConnection},
		{"a public URL from a workload is fetched as any outbound request", true, gw,
			"https://files.example/a.pdf", "https://files.example/a.pdf", routeOutbound},
		{"a remote server's own origin keeps the connection's credentials", false, "https://mcp.example/mcp",
			"https://mcp.example/files/a.pdf", "https://mcp.example/files/a.pdf", routeConnection},
		{"another origin does not", false, "https://mcp.example/mcp",
			"https://cdn.example/a.pdf", "https://cdn.example/a.pdf", routeOutbound},
		{"a remote server cannot point at loopback", false, "https://mcp.example/mcp",
			"http://localhost/a.pdf", "http://localhost/a.pdf", routeOutbound},
	} {
		got, route, err := routeLinkedFile(c.container, id, c.endpoint, c.link)
		if err != nil || got != c.want || route != c.route {
			t.Errorf("%s: %q %v %v, want %q %v", c.name, got, route, err, c.want, c.route)
		}
	}
	if _, _, err := routeLinkedFile(true, id, gw, "http://localhost:8765/"); err == nil {
		t.Error("a link to the workload's root was routed")
	}
}
