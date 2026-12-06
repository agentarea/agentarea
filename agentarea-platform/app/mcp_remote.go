package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/gateway"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/service"
)

var errRuntimeElsewhere = errors.New("the MCP runtime does not run in this process")

// managerGateway is the MCP runtime of a role that runs none (events): a tool call goes to the
// MCP manager's demand gateway over HTTP, authorized by the gateway secret, as MCP Events do.
type managerGateway struct{ proxy *httputil.ReverseProxy }

var _ service.Runtime = (*managerGateway)(nil)

func newManagerGateway(managerURL, secret string, rt http.RoundTripper) (*managerGateway, error) {
	u, err := url.Parse(managerURL)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("MCP manager URL %q is not an absolute URL", managerURL)
	}
	if secret == "" {
		return nil, errors.New("the MCP gateway secret is not set")
	}
	return &managerGateway{proxy: &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(u)
			r.Out.Header.Set(gateway.AuthHeader, "Bearer "+secret)
		},
		Transport:     rt,
		FlushInterval: -1,
	}}, nil
}

func (g *managerGateway) Gateway() http.Handler { return g.proxy }

func (g *managerGateway) Retire(context.Context, string) error { return errRuntimeElsewhere }

func (g *managerGateway) Health(context.Context, string) (service.RuntimeHealth, error) {
	return service.RuntimeHealth{}, errRuntimeElsewhere
}

func (g *managerGateway) Validate(context.Context, string, map[string]any) (service.RuntimeValidation, error) {
	return service.RuntimeValidation{}, errRuntimeElsewhere
}

func (g *managerGateway) ImportPackage(context.Context, string) (service.ImportedPackage, error) {
	return service.ImportedPackage{}, errRuntimeElsewhere
}
