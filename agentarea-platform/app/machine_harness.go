package app

import (
	"fmt"
	"log/slog"

	"github.com/redis/go-redis/v9"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	kevents "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/events"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/catalog"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/governance"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/projects"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs"
	clusterauthn "github.com/agentarea/agentarea/agentarea-platform/internal/profiles/cluster/authn"
	clusterblob "github.com/agentarea/agentarea/agentarea-platform/internal/profiles/cluster/blob"
	"github.com/agentarea/agentarea/agentarea-platform/internal/profiles/cluster/durable"
)

// machineHarnessDeps are what the mcp role, which holds machines' sockets without the API's
// modules, gives the harness role of those machines (ADR-0076).
type machineHarnessDeps struct {
	DB            db.Database
	Graph         authz.Graph
	Blob          *clusterblob.Client
	Redis         redis.Cmdable
	Broker        kevents.Broker
	Durable       *durable.Durable
	GatewaySecret string
	Extensions    *extensions
	Log           *slog.Logger
}

// holdMachineHarnesses has the process open, through each machine socket it holds, the runner
// sockets of the harness clients bound to the machine, and run their turn workers here.
func holdMachineHarnesses(dp *dataplanes.Module, d machineHarnessDeps) error {
	if !dp.Hosts() {
		return nil
	}
	if d.GatewaySecret == "" {
		return fmt.Errorf("a process holding machines' sockets runs their harness turns, which need AGENTAREA_MCP_GATEWAY_SECRET")
	}
	tokens, err := clusterauthn.NewTurnTokens(d.GatewaySecret, nil)
	if err != nil {
		return fmt.Errorf("turn tokens: %w", err)
	}
	ag := agents.New(agents.Deps{DB: d.DB, Graph: d.Graph, Blob: d.Blob.Artifacts(), Log: d.Log, SkillDeps: agents.SkillDeps{
		// What a turn's agent is offered of its skills is the install policy's to say, here as in the API.
		CatalogItems:       catalog.New(catalog.Deps{DB: d.DB, Authority: authz.WorkspaceScoped{}, Log: d.Log}).Installs(),
		SkillInstallPolicy: governance.New(governance.Deps{DB: d.DB, Log: d.Log}).InstallPolicy(),
	}})
	dp.UseClients(ag.MachineClients())
	host := runs.NewRunnerSurface(runs.RunnerDeps{
		DB: d.DB, Machines: dp.Identities(), Clients: ag.RunnerClients(),
		Projects: projects.New(projects.Deps{DB: d.DB, Graph: d.Graph, Log: d.Log}).RunInstructions(), Graph: d.Graph, Slugs: identity.New(identity.Deps{DB: d.DB, Log: d.Log}).WorkspaceSlugs(),
		Broker: d.Broker, Redis: d.Redis, FileStoreHost: d.Blob.PublicHost(), Workers: d.Durable, Tokens: tokens,
		Live: clusterauthn.NewLiveTurns(d.Redis), Entitlement: d.Extensions.entitlement(), Log: d.Log,
	}).Host()
	if host == nil {
		return fmt.Errorf("a process holding machines' sockets cannot run their harness turns")
	}
	dp.Hold(host)
	return nil
}
