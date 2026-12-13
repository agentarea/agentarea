package api

import (
	"context"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
)

// Lookup answers whether MCP server instances are visible to a workspace and
// what they are called: its own, or managed by the platform
// (MCPServerInstanceRepository's visibility).
type Lookup interface {
	MCPInstanceExists(ctx context.Context, ws scope.Workspace, id string) (bool, error)
	// MCPInstanceNames maps each id of ids visible to ws to its name.
	MCPInstanceNames(ctx context.Context, ws scope.Workspace, ids []string) (map[string]string, error)
	// Connections maps each id of ids visible to ws, of either kind, to its name and kind.
	Connections(ctx context.Context, ws scope.Workspace, ids []string) (map[string]ConnectionRef, error)
}

// Kinds of a connection (ADR-0071).
const (
	KindMCP     = "mcp"
	KindOpenAPI = "openapi"
)

// ConnectionRef is a connection's name and kind (KindMCP or KindOpenAPI).
// Platform is set when the platform manages it: every workspace may use it.
type ConnectionRef struct {
	Name     string
	Kind     string
	Platform bool
}

// App is a connection as a folder opens it as an app: what the app page
// renders it from. Tools are the stored tools, as the server advertised them
// or as the API's spec lists them. Transport and VerificationStatus are an MCP
// server's; an API connection has neither.
type App struct {
	ID                 string
	Name               string
	Kind               string
	Transport          string
	VerificationStatus string
	Tools              []any
}

// Apps reads the connections a folder opens as apps.
type Apps interface {
	// App is the connection of ws with id, of either kind; false when ws has none.
	App(ctx context.Context, ws scope.Workspace, id string) (App, bool, error)
}

// Attachable is what attaching a connection to a client reads: whether ws sees
// an MCP instance or an OpenAPI connection (its own or the platform's), whether
// the platform manages it, and what OpenAPI connections are called.
type Attachable interface {
	MCPInstance(ctx context.Context, ws scope.Workspace, id string) (found, platform bool, err error)
	OpenAPIConnection(ctx context.Context, ws scope.Workspace, id string) (found, platform bool, err error)
	OpenAPIConnectionNames(ctx context.Context, ws scope.Workspace, ids []string) (map[string]string, error)
	// Kinds maps each id of ids ws sees to its connection's kind (KindMCP or KindOpenAPI).
	Kinds(ctx context.Context, ws scope.Workspace, ids []string) (map[string]string, error)
}
