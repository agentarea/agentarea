package service

import (
	"context"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	runsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

// ClientMCPNames names the MCP server instances a workspace sees: its own and
// the platform's (connections api.Lookup).
type ClientMCPNames interface {
	MCPInstanceNames(ctx context.Context, ws scope.Workspace, ids []string) (map[string]string, error)
}

// ClientConnections is what attaching connections to a client reads (connections module).
type ClientConnections interface {
	// MCPInstance: found when ws sees the instance (its own or the platform's);
	// platform when the platform manages it (managed_by).
	MCPInstance(ctx context.Context, ws scope.Workspace, id string) (found, platform bool, err error)
	// OpenAPIConnection is MCPInstance for an OpenAPI connection.
	OpenAPIConnection(ctx context.Context, ws scope.Workspace, id string) (found, platform bool, err error)
	// OpenAPIConnectionNames maps each id of ids ws sees to its name.
	OpenAPIConnectionNames(ctx context.Context, ws scope.Workspace, ids []string) (map[string]string, error)
	// Kinds maps each id of ids ws sees to its connection's kind (mcp or openapi).
	Kinds(ctx context.Context, ws scope.Workspace, ids []string) (map[string]string, error)
}

// ClientMachine is a machine of the workspace as binding a client to it reads it (dataplanes).
type ClientMachine struct {
	Revoked bool
	// Harness: the machine reported the harness role; Harnesses are the kinds it runs.
	Harness   bool
	Harnesses []string
	// OwnerID is the person whose own machine it is; "" for the workspace's.
	OwnerID string
}

// ClientMachines reads the machines a client may be bound to (dataplanes module).
type ClientMachines interface {
	// Machine is the session workspace's machine, held against a concurrent revoke until the
	// session's transaction ends; false when it has none.
	Machine(ctx context.Context, s db.Session, id string) (ClientMachine, bool, error)
}

// ClientPorts are the client routes' own ports; a nil port answers 501 where it is needed.
type ClientPorts struct {
	// APIURL is AppSettings.API_URL, the base of each client's mcp_endpoint_url.
	APIURL      string
	MCPNames    ClientMCPNames
	Connections ClientConnections
	// Machines checks the machine a client is bound to; nil answers 501 for binding one.
	Machines ClientMachines
	// Turns fails the turns in progress of a client moved off its machine (runs); nil answers 501 for binding one.
	Turns runsapi.ClientTurns
}
