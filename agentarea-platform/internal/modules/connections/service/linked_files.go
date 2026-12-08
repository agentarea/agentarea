package service

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/netguard"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/mcpclient"
)

// linkRoute is how a file a server linked to is fetched: through the
// connection (its transport and credentials) or as any outbound request.
type linkRoute int

const (
	routeConnection linkRoute = iota + 1
	routeOutbound
)

// routeLinkedFile is the URL a linked file is fetched from and its route. A
// workload knows itself only under the loopback name the gateway calls it
// by, so a link there goes through the gateway's file route; a remote
// server's link on its own origin keeps the connection's credentials; any
// other URL is an outbound request without them.
func routeLinkedFile(container bool, instanceID, endpoint, link string) (string, linkRoute, error) {
	u, err := url.Parse(link)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", 0, fmt.Errorf("%q is not an http(s) URL", link)
	}
	if container && isLoopback(u.Hostname()) {
		p := strings.TrimPrefix(u.EscapedPath(), "/")
		if p == "" {
			return "", 0, fmt.Errorf("%q names no file", link)
		}
		out := gatewayBase + "/mcp/" + instanceID + "/files/" + p
		if u.RawQuery != "" {
			out += "?" + u.RawQuery
		}
		return out, routeConnection, nil
	}
	if !container {
		if e, err := url.Parse(endpoint); err == nil && e.Scheme == u.Scheme && e.Host == u.Host {
			return link, routeConnection, nil
		}
	}
	return link, routeOutbound, nil
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// linkedFile opens the file a server linked to as a stream, by the route its
// URL names; the answer's content type, when it gives one.
func (s *Service) linkedFile(inst domain.Instance, o mcpclient.Options, link string) func(context.Context) (io.ReadCloser, string, error) {
	return func(ctx context.Context) (io.ReadCloser, string, error) {
		target, route, err := routeLinkedFile(domain.IsContainer(inst.Transport), inst.ID, o.URL, link)
		if err != nil {
			return nil, "", err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return nil, "", err
		}
		rt := o.RoundTripper
		if route == routeConnection {
			for k, vs := range o.Headers {
				req.Header[k] = append([]string(nil), vs...)
			}
		} else {
			rt = s.d.Out.Transport(netguard.Member)
		}
		resp, err := (&http.Client{Transport: rt}).Do(req)
		if err != nil {
			return nil, "", netguard.SafeURLError(err)
		}
		if resp.StatusCode != http.StatusOK {
			_ = resp.Body.Close()
			return nil, "", fmt.Errorf("fetching %s answered %d", link, resp.StatusCode)
		}
		return resp.Body, resp.Header.Get("Content-Type"), nil
	}
}
