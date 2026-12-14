package service

import (
	"context"
	"errors"
	"math"
	"sync"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	ksecrets "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/secrets"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/toolname"
	governanceapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/governance/api"
)

// Consumer is ConnectionConsumer: an agent attaching the connection.
type Consumer struct {
	AgentID      string
	AgentName    string
	AgentSlug    string
	EnabledTools []string
	ConfirmTools []string
}

// mcpToolTicked is mcp_tool_ticked: an approval rule on the tool, old spelling included.
func mcpToolTicked(serverRef, tool string, targets map[string]bool) bool {
	return targets["tool:"+toolname.ToolTarget(serverRef, tool)] || targets["tool:"+tool]
}

// Consumers is GET /connections/{id}/consumers: the agents whose saved tools
// attach the connection, of either kind, with the tools they enabled and
// which of those need confirmation.
func (s *Service) Consumers(ctx context.Context, c authn.Caller, id uuid.UUID) ([]Consumer, error) {
	it, err := s.itemOf(ctx, c, id)
	if err != nil {
		return nil, err
	}
	var name string
	if it.Instance != nil {
		name = it.Instance.Instance.Name
	} else {
		name = it.API.Connection.Name
	}
	uses, err := s.d.Agents.MCPConsumers(ctx, c.Workspace, id.String(), name)
	if err != nil {
		return nil, err
	}
	agentIDs := make([]string, 0, len(uses))
	for _, u := range uses {
		agentIDs = append(agentIDs, u.AgentID)
	}
	targets, err := s.d.Approvals.Targets(ctx, c.Workspace, agentIDs)
	if err != nil {
		return nil, err
	}
	out := make([]Consumer, 0, len(uses))
	for _, u := range uses {
		ticked := map[string]bool{}
		for _, t := range targets[u.AgentID] {
			ticked[t] = true
		}
		confirm := []string{}
		for _, name := range u.EnabledTools {
			if mcpToolTicked(u.ServerRef, name, ticked) {
				confirm = append(confirm, name)
			}
		}
		out = append(out, Consumer{AgentID: u.AgentID, AgentName: u.AgentName, AgentSlug: u.AgentSlug,
			EnabledTools: u.EnabledTools, ConfirmTools: confirm})
	}
	return out, nil
}

// toolNames is _instance_tool_names: each advertised tool's name once.
func toolNames(inst domain.Instance) []string {
	var out []string
	for _, t := range inst.AvailableTools() {
		m, ok := t.(map[string]any)
		if !ok {
			continue
		}
		if n, ok := m["name"].(string); ok && n != "" && !contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

func (s *Service) instanceToolPolicies(inst domain.Instance, rules []WorkspaceRule, pdp *governanceapi.ToolRules) []ToolPolicy {
	names := toolNames(inst)
	out := make([]ToolPolicy, 0, len(names))
	for _, n := range names {
		out = append(out, ToolPolicyOf(n, "tool:"+toolname.ToolTarget(inst.ID, globLiteral(n)),
			toolname.ToolTarget(inst.ID, n), toolname.MCPNarrowingNames(inst.Name, n), rules, pdp))
	}
	return out
}

// InstanceToolPolicies is an MCP server's tools beside the workspace's
// default and the PDP's verdict on each.
func (s *Service) InstanceToolPolicies(ctx context.Context, c authn.Caller, id uuid.UUID) ([]ToolPolicy, error) {
	inst, err := s.GetInstance(ctx, c, id)
	if err != nil {
		return nil, err
	}
	rules, p, err := s.d.Policies.Workspace(ctx, c)
	if err != nil {
		return nil, err
	}
	return s.instanceToolPolicies(inst, rules, governanceapi.CompileToolRules(&p)), nil
}

// ConnectionTools is one connection's tools on the agent editor.
type ConnectionTools struct {
	ConnectionID string
	Kind         string
	Tools        []ToolPolicy
}

// AllToolPolicies is GET /connections/tool-policies: the tools of every
// connection the caller may read, of either kind, in one read. Rows are
// selected in the DB and asked of the graph in one batch (ADR-0070); a
// platform-managed one has no tuples and is readable by every workspace.
func (s *Service) AllToolPolicies(ctx context.Context, c authn.Caller) ([]ConnectionTools, error) {
	insts, _, err := s.listInstances(ctx, c)
	if err != nil {
		return nil, err
	}
	var conns []domain.Connection
	err = s.read(ctx, c, func(sess db.Session) (err error) {
		conns, err = s.d.Connections.List(ctx, sess, ConnectionFilter{}, math.MaxInt32, 0)
		return err
	})
	if err != nil {
		return nil, err
	}
	var asked []string
	for _, r := range insts {
		if !r.PlatformManaged() {
			asked = append(asked, r.ID)
		}
	}
	for _, r := range conns {
		if !r.PlatformManaged() {
			asked = append(asked, r.ID)
		}
	}
	readable, err := s.readableIDs(ctx, c, asked)
	if err != nil {
		return nil, err
	}
	rules, p, err := s.d.Policies.Workspace(ctx, c)
	if err != nil {
		return nil, err
	}
	pdp := governanceapi.CompileToolRules(&p)
	out := make([]ConnectionTools, 0, len(insts)+len(conns))
	for _, r := range insts {
		if r.PlatformManaged() || readable[r.ID] {
			out = append(out, ConnectionTools{ConnectionID: r.ID, Kind: api.KindMCP, Tools: s.instanceToolPolicies(r, rules, pdp)})
		}
	}
	for _, r := range conns {
		if r.PlatformManaged() || readable[r.ID] {
			out = append(out, ConnectionTools{ConnectionID: r.ID, Kind: api.KindOpenAPI, Tools: apiToolPolicies(r, rules, pdp)})
		}
	}
	return out, nil
}

// InstanceEnvironment is get_instance_environment: the names of the
// instance's env vars that hold a value; none for an instance it cannot see.
func (s *Service) InstanceEnvironment(ctx context.Context, c authn.Caller, id uuid.UUID) ([]string, error) {
	out := []string{}
	err := s.read(ctx, c, func(sess db.Session) error {
		inst, ok, err := s.d.Instances.Get(ctx, sess, id)
		if err != nil {
			return err
		}
		if !ok {
			return ErrInstanceNotFound()
		}
		m := s.d.Secrets.Manager(sess, c.UserID)
		for _, n := range inst.EnvVars() {
			v, err := m.Get(ctx, domain.InstanceSecretName(inst.ID, n))
			if errors.Is(err, ksecrets.ErrNotFound) {
				continue
			}
			if err != nil {
				return err
			}
			if v != "" && !contains(out, n) {
				out = append(out, n)
			}
		}
		return nil
	})
	return out, err
}

// ContainerHealth is one workload's health as the workspace may see it.
type ContainerHealth struct {
	InstanceID string
	Name       string
	Healthy    bool
	Status     string
}

// ContainersHealth is GET /health/containers: the runtime's report of each
// instance the workspace sees; a report is never a failure of the request.
func (s *Service) ContainersHealth(ctx context.Context, c authn.Caller) ([]ContainerHealth, error) {
	rows, _, err := s.listInstances(ctx, c)
	if err != nil {
		return nil, err
	}
	out := make([]ContainerHealth, len(rows))
	var wg sync.WaitGroup
	for i, r := range rows {
		wg.Add(1)
		go func() {
			defer wg.Done()
			row := ContainerHealth{InstanceID: r.ID, Name: r.Name}
			h, err := s.d.Runtime.Health(ctx, r.ID)
			switch {
			case errors.Is(err, ErrRuntimeNotRunning):
				row.Status = "not_running"
			case err != nil:
				s.d.Log.ErrorContext(ctx, "MCP runtime health read failed", "instance_id", r.ID, "error", err)
				row.Status = "error"
			default:
				row.Healthy, row.Status = h.Healthy, h.Status
				if row.Status == "" {
					row.Status = "unhealthy"
					if h.Healthy {
						row.Status = "healthy"
					}
				}
			}
			out[i] = row
		}()
	}
	wg.Wait()
	return out, nil
}

// CheckResult is POST /check's answer.
type CheckResult struct {
	Valid   bool
	Message string
	Details map[string]any
}

// CheckConfiguration is POST /check: the runtime's dry-run validation of a
// spec; a runtime it cannot reach is 503.
func (s *Service) CheckConfiguration(ctx context.Context, jsonSpec any) (CheckResult, error) {
	spec, ok := jsonSpec.(map[string]any)
	if !ok {
		return CheckResult{Message: "Configuration validation failed: json_spec must be an object"}, nil
	}
	v, err := s.d.Runtime.Validate(ctx, "validation-test", spec)
	if err != nil {
		s.d.Log.WarnContext(ctx, "MCP runtime validation unreachable", "error", err)
		return CheckResult{}, &domain.Unavailable{Msg: "Unable to connect to container manager for validation"}
	}
	if !v.Valid {
		return CheckResult{Message: "Configuration validation failed: " + v.Message}, nil
	}
	return CheckResult{Valid: true, Message: "Configuration is valid", Details: v.Details}, nil
}
