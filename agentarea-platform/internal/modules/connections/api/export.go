package api

import (
	"context"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
)

// ExportInstance is an MCP server instance as the workspace config export reads it.
type ExportInstance struct {
	ID, Name string
	// Platform is a connection the deployment supplies: never exported.
	Platform bool
	// Spec is get_transport_spec_for_instance.
	Spec wirejson.Object
	// EnvVars is get_configured_env_vars.
	EnvVars        []string
	ContextSigning bool
	// Machine is the name of the machine the connection runs on; empty
	// for the platform, and for a machine a bundle cannot find by its name
	// (revoked, gone, sharing its name, or a deployment without data planes
	// now). RunOn is where it runs (platform, machine, machines).
	Machine string
	RunOn   string
}

// ExportParam is a header or query parameter of an API connection: a secret
// one carries no value.
type ExportParam struct {
	Name   string
	Secret bool
	Value  *string
}

// ExportOpenAPI is an API connection as the workspace config export reads it.
type ExportOpenAPI struct {
	ID, Name, Description, BaseURL string
	// Platform is a connection the deployment supplies: never exported.
	Platform bool
	SpecURL  *string
	// Spec is the stored spec when there is no SpecURL, or when SpecURL
	// carries a query string or credentials; nil when none.
	Spec any
	// Auth is an auth config (OAuth or API key) the export cannot carry.
	Auth           bool
	Headers, Query []ExportParam
	// Variables are the URL variables, every one a secret.
	Variables []string
}

// MCPExports lists the connections for the workspace config export.
type MCPExports interface {
	// ExportInstances is MCPServerInstanceService.list() in its order, each
	// with its transport spec. A spec that is gone is an error naming it.
	ExportInstances(ctx context.Context, c authn.Caller) ([]ExportInstance, error)
	// ExportOpenAPIs are the API connections the workspace sees, in list order.
	ExportOpenAPIs(ctx context.Context, c authn.Caller) ([]ExportOpenAPI, error)
}
