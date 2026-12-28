package connections

import (
	catalogapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/catalog/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/handlers"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/service"
)

// AppBundles is what a bundle deploy reads and writes of apps.
func (m *Module) AppBundles() catalogapi.BundleApps {
	return handlers.BundleApps{T: platformApps{m}.h}
}

// Bundles is what a bundle deploy reads and writes of MCP connections.
func (m *Module) Bundles() catalogapi.BundleMCPs {
	return service.BundleMCPs{S: func() *service.Service { return m.svc }}
}

// OpenAPIBundles is what a bundle deploy reads and writes of OpenAPI connections.
func (m *Module) OpenAPIBundles() catalogapi.BundleOpenAPIs {
	return service.BundleOpenAPIs{S: func() *service.Service { return m.svc }}
}
