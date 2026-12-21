package agents

import (
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/handlers"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/service"
)

// ClientDeps are the ports only the client routes (registered harnesses and their machines) need.
type ClientDeps struct {
	// ClientAPIURL is AppSettings.API_URL, the base of each client's mcp_endpoint_url.
	ClientAPIURL string
	// ClientMCPNames names visible MCP instances (connections api.Lookup); nil answers 501
	// for a client with MCP instances attached.
	ClientMCPNames service.ClientMCPNames
	// ClientConnections checks and names MCP instances and OpenAPI connections; nil answers
	// 501 for attaching them and for a client with OpenAPI connections.
	ClientConnections service.ClientConnections
	// ClientMachines checks the machine a client is bound to (dataplanes); nil answers 501.
	ClientMachines service.ClientMachines
}

func (m *Module) clients() *service.Clients {
	return service.NewClients(m.svc, service.ClientPorts{
		APIURL: m.d.ClientAPIURL, MCPNames: m.d.ClientMCPNames, Connections: m.d.ClientConnections, Machines: m.d.ClientMachines,
	})
}

// ClientsToolset is what the platform MCP clients toolset calls; nil without a full graph.
func (m *Module) ClientsToolset() api.Clients {
	if m.svc == nil {
		return nil
	}
	return handlers.ClientsToolset{Svc: m.svc, Clients: m.clients()}
}
