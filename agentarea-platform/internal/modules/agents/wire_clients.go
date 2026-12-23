package agents

import (
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/handlers"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/service"
	runsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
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
	// ClientTurns fails the turns of a client moved off its machine (runs); nil answers 501 for binding one.
	ClientTurns runsapi.ClientTurns
}

func (m *Module) clients() *service.Clients {
	return service.NewClients(m.svc, service.ClientPorts{
		APIURL: m.d.ClientAPIURL, MCPNames: m.d.ClientMCPNames, Connections: m.d.ClientConnections, Machines: m.d.ClientMachines, Turns: m.d.ClientTurns,
	})
}

// UseClientTurns sets what fails the turns of a client moved off its machine (runs, built after agents); call it before serving.
func (m *Module) UseClientTurns(t runsapi.ClientTurns) { m.d.ClientTurns = t }

// ClientsToolset is what the platform MCP clients toolset calls; nil without a full graph.
func (m *Module) ClientsToolset() api.Clients {
	if m.svc == nil {
		return nil
	}
	return handlers.ClientsToolset{Svc: m.svc, Clients: m.clients()}
}
