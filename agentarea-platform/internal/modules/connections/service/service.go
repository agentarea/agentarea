// Package service holds connections' use cases: the auth configs, OAuth links,
// OpenAPI connections and the lookups other modules read.
package service

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/analytics"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	agentsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/mcpclient"
	dataplanesapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
	runsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	walletapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/wallet/api"
)

// Deps are the service's ports.
type Deps struct {
	DB          db.Database
	Auth        AuthStore
	Links       LinkStore
	Connections ConnectionStore
	// OpenAPIWrites is the openapi_connections writes and full reads (store.OpenAPI).
	OpenAPIWrites OpenAPIWriteStore
	// Accounts is the end users' accounts behind API connections (store.Accounts).
	Accounts    AccountStore
	Instances   InstanceStore
	AppVersions AppVersionStore
	Secrets     Secrets
	Catalog     Catalog
	Graph       Graph
	// Specs is catalog's mcp_servers; Runtime the in-process MCP runtime;
	// Agents agents' tools scan; Policies governance's tool policy reads;
	// Out the outbound HTTP; KV the OAuth state store. A nil port leaves
	// the routes that need it unmounted.
	Specs    Specs
	Runtime  Runtime
	Agents   AgentTools
	Policies ToolPolicies
	// Approvals is agents' approval rule targets (governance).
	Approvals AgentApprovals
	// RuleRefs is governance's deny and approval rules on named tools; a
	// rename is refused while one names the connection (nil refuses every rename).
	RuleRefs ToolRuleRefs
	Out      Outbound
	KV       KV
	// OAuthStore is the OAuth connect flow's writes; CatalogItems catalog's
	// one-click API items (nil: catalog-item sign-ins answer 503).
	OAuthStore   OAuthStore
	CatalogItems CatalogItems
	// ItemIcons is catalog's logos of the items connections are made from; nil shows none.
	ItemIcons ItemIcons
	// ClientBundles is agents' read of a client's attachments (/mcp/clients);
	// Audit governance's audit trail of the client endpoint's tool calls
	// (nil: calls run unaudited, logged).
	ClientBundles ClientBundles
	// SavedTasks reads the saved task a client's call runs, for its policy; nil refuses such calls.
	SavedTasks agentsapi.Standing
	Audit      AuditWriter
	// Wallets pays the 402s of runs' calls from the agent's wallet; nil pays none.
	Wallets walletapi.Wallets
	// HeldCalls is runs' approval gate of calls the policy holds; nil refuses them.
	HeldCalls runsapi.HeldCalls
	// ClientCalls prices, caps and meters calls outside a run; nil runs them unmetered.
	ClientCalls runsapi.ClientToolCalls
	// TaskFiles signs downloads of a runner turn's task files; nil offers no download tool.
	TaskFiles runsapi.TaskFileURLs
	// CallerFiles opens a workspace file a caller outside a run sends through a
	// connection, as that caller may read it; nil sends none.
	CallerFiles func(ctx context.Context, c authn.Caller, path string) (api.CallFile, error)
	// TaskAccess is nil when the caller in ctx may act on a task of its
	// workspace (runs' rule); unset refuses every call made for a task.
	TaskAccess func(ctx context.Context, taskID string) error
	// EgressExits is governance's binding check; nil where the edition has
	// no egress exits, so no instance binds one and no server requires one.
	EgressExits EgressExitBinding
	// Machines is dataplanes' choice of the machine a connection runs on;
	// nil where the deployment has no data planes, so none names one.
	Machines dataplanesapi.Choices
	Config   Config
	// Stamps is the queue of last-dispatch stamps and Verdicts the MCP era
	// verdict cache; the module owns both and hands them to every Service it builds.
	Stamps   *Stamps
	Verdicts *mcpclient.Verdicts
	// Admin refuses a caller in ctx who is not an admin of its workspace.
	Admin func(ctx context.Context) error
	// APIURL and AppURL are the public bases of the API and the webapp.
	APIURL string
	AppURL string
	Log    *slog.Logger
	// Counter counts connector checks and OAuth connects for usage analytics; nil counts nothing.
	Counter analytics.Counter
	// Now is the clock; nil is time.Now.
	Now func() time.Time
	// NewID mints row ids; nil is uuid.New.
	NewID func() uuid.UUID
}

// Service is the connections use cases.
type Service struct {
	d         Deps
	perms     authz.Permissions
	discovery hydraDiscoveryCache
	// installTokens caches the installation tokens of bound connections.
	installTokens *installationTokens
}

// New builds the service.
func New(d Deps) *Service {
	if d.Stamps == nil || d.Verdicts == nil {
		panic("connections: Deps.Stamps and Deps.Verdicts are required")
	}
	if d.Log == nil {
		d.Log = slog.New(slog.DiscardHandler)
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.NewID == nil {
		d.NewID = uuid.New
	}
	s := &Service{d: d, installTokens: &installationTokens{}}
	if d.Graph != nil {
		s.perms = authz.NewPermissions(d.Graph, d.Log)
	}
	return s
}

// Require is route_authz.requires(permission, resource): the caller must hold
// the permission on the resource in the graph.
func (s *Service) Require(ctx context.Context, c authn.Caller, permission, resourceType, id string) error {
	return s.perms.Require(ctx, c, permission, resourceType, id)
}

func (s *Service) read(ctx context.Context, c authn.Caller, fn func(db.Session) error) error {
	sess, release, err := s.d.DB.Read(ctx, c.Workspace)
	if err != nil {
		return err
	}
	defer release()
	return fn(sess)
}
