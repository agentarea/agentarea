package api

import (
	"context"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
)

// WorkspaceRule is one enabled workspace-subject rule as a connection's
// Tools page reads it (_tool_policies._default_verdict).
type WorkspaceRule struct {
	Target       string
	Effect       string
	HasCondition bool
	// NamesApprovers: an approval rule whose params name its approvers.
	NamesApprovers bool
}

// ToolPolicies is what connections reads of the policy layers.
type ToolPolicies interface {
	// Workspace is workspace_tool_policy: the workspace's enabled rules and
	// its resolved layer; ErrPolicyRefused when the layer does not validate.
	Workspace(ctx context.Context, c authn.Caller) ([]WorkspaceRule, Policy, error)
	// Effective is the workspace and user layers resolved, which a direct
	// tool call through a connection is judged by.
	Effective(ctx context.Context, ws scope.Workspace, userID string) (Policy, error)
}

// ToolRuleRef is one enabled rule that denies a tool or holds it for
// approval (escalation_rules, approvers_by_tool), of any subject.
type ToolRuleRef struct {
	ID, Effect, SubjectType, SubjectID string
	// Tool is the rule's tool target value: a name or an fnmatch pattern.
	Tool string
}

// ToolRuleRefs reads the rules a tool's name may be denied or held by.
type ToolRuleRefs interface {
	// RestrictingToolRules is every enabled deny and approval rule of the
	// caller's workspace that targets a named tool (tool:<name>, not "*").
	RestrictingToolRules(ctx context.Context, c authn.Caller) ([]ToolRuleRef, error)
}

// ApprovalTargets reads agents' approval rules (approval_targets_for_agents).
type ApprovalTargets interface {
	// Targets are the targets of the enabled approval rules of each of
	// agentIDs that has any.
	Targets(ctx context.Context, ws scope.Workspace, agentIDs []string) (map[string][]string, error)
}
