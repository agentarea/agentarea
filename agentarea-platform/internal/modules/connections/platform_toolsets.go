package connections

import (
	"context"
	"encoding/json"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/handlers"
)

// PlatformMCPServers and PlatformConnectorTools serve the mcp_servers (specs
// only) and tools toolsets. Each reads the service as last built, and the
// workspace slugs from the toolset providers, on every call.
func (m *Module) PlatformMCPServers() api.PlatformMCPServers { return platformMCPServers{m} }

// PlatformConnectionTools serves the connections toolset (ADR-0071), reading the
// service as last built on every call.
func (m *Module) PlatformConnectionTools() api.PlatformConnectionTools { return platformConnections{m} }

type platformConnections struct{ m *Module }

func (p platformConnections) h() handlers.ConnectionsToolset {
	return handlers.ConnectionsToolset{Svc: p.m.svc, Slugs: p.m.providers().Slugs}
}

func (p platformConnections) List(ctx context.Context, c authn.Caller, kind string, limit, offset int) ([]json.RawMessage, int, error) {
	return p.h().List(ctx, c, kind, limit, offset)
}

func (p platformConnections) Get(ctx context.Context, c authn.Caller, id string) (json.RawMessage, error) {
	return p.h().Get(ctx, c, id)
}

func (p platformConnections) Create(ctx context.Context, c authn.Caller, doc json.RawMessage) (json.RawMessage, error) {
	return p.h().Create(ctx, c, doc)
}

func (p platformConnections) Update(ctx context.Context, c authn.Caller, id string, doc json.RawMessage) (json.RawMessage, error) {
	return p.h().Update(ctx, c, id, doc)
}

func (p platformConnections) Delete(ctx context.Context, c authn.Caller, id string) error {
	return p.h().Delete(ctx, c, id)
}

func (p platformConnections) DiscoverTools(ctx context.Context, c authn.Caller, id string) (json.RawMessage, *api.ConnectAction, error) {
	return p.h().DiscoverTools(ctx, c, id)
}

// PlatformApps serves the apps toolset, reading the service as last built on every call.
func (m *Module) PlatformApps() api.PlatformApps { return platformApps{m} }

type platformApps struct{ m *Module }

func (p platformApps) h() handlers.AppsToolset {
	providers := p.m.providers()
	return handlers.AppsToolset{Svc: p.m.svc, Slugs: providers.Slugs, WorkspaceTools: providers.AppReads}
}

func (p platformApps) Guide() string { return p.h().Guide() }

func (p platformApps) Publish(ctx context.Context, c authn.Caller, in api.AppPublish) (api.PublishedApp, error) {
	return p.h().Publish(ctx, c, in)
}

func (p platformApps) UseVersion(ctx context.Context, c authn.Caller, id string, version int) (api.PublishedApp, error) {
	return p.h().UseVersion(ctx, c, id, version)
}

func (p platformApps) Source(ctx context.Context, c authn.Caller, id string) (json.RawMessage, error) {
	return p.h().Source(ctx, c, id)
}

func (p platformApps) Versions(ctx context.Context, c authn.Caller, id string) (json.RawMessage, error) {
	return p.h().Versions(ctx, c, id)
}

func (m *Module) PlatformConnectorTools() api.PlatformConnectorTools {
	return platformConnectorTools{m}
}

type platformMCPServers struct{ m *Module }

func (p platformMCPServers) h() handlers.MCPServersToolset {
	return handlers.MCPServersToolset{Svc: p.m.svc, Slugs: p.m.providers().Slugs}
}

type platformConnectorTools struct{ m *Module }

func (p platformConnectorTools) h() handlers.ConnectorToolsToolset {
	return handlers.ConnectorToolsToolset{Svc: p.m.svc, Slugs: p.m.providers().Slugs}
}

func (p platformConnectorTools) Searchable(ctx context.Context, c authn.Caller, connector *string) ([]api.Connector, error) {
	return p.h().Searchable(ctx, c, connector)
}

func (p platformConnectorTools) Call(ctx context.Context, c authn.Caller, connector, tool string, args json.RawMessage, mode api.CallMode) (api.ConnectorCall, error) {
	return p.h().Call(ctx, c, connector, tool, args, mode)
}

func (p platformMCPServers) GetSpec(ctx context.Context, c authn.Caller, id string) (api.MCPSpec, error) {
	return p.h().GetSpec(ctx, c, id)
}

func (p platformMCPServers) CreateSpec(ctx context.Context, c authn.Caller, doc json.RawMessage) (api.MCPSpec, error) {
	return p.h().CreateSpec(ctx, c, doc)
}

func (p platformMCPServers) UpdateSpec(ctx context.Context, c authn.Caller, id string, doc json.RawMessage) (api.MCPSpec, error) {
	return p.h().UpdateSpec(ctx, c, id, doc)
}

func (p platformMCPServers) DeleteSpec(ctx context.Context, c authn.Caller, id string) (bool, error) {
	return p.h().DeleteSpec(ctx, c, id)
}

func (p platformMCPServers) ListSpecs(ctx context.Context, c authn.Caller, q api.SpecListing) ([]api.MCPSpec, int, error) {
	return p.h().ListSpecs(ctx, c, q)
}
