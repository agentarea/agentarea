package domain

import (
	"reflect"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

// ADR-0071: a policy carried by a run from before the migration names its
// connection tools conn:, once, whatever their kind, and only those.
func TestConnPolicyNamesRenamesConnectionToolsOnly(t *testing.T) {
	yes := true
	carried := api.Policy{
		Tools: &api.ToolsPolicy{
			Allowed: []string{"mcp:fs:read", "openapi:pets:list", "shell", "conn:fs:read"},
			Denied:  []string{"mcp:crm:create_*", "tool:openapi:pets:delete", "mcp_like:x"},
		},
		Approval: &api.ApprovalPolicy{
			RequiresHumanApproval: &yes,
			EscalationRules:       []string{"openapi:pets:*", "send_email"},
			Approvers:             []string{"user:a"},
			ApproversByTool: map[string][]string{
				"mcp:crm:create_*":  {"user:a"},
				"conn:crm:create_*": {"user:b", "user:a"},
				"send_email":        {},
			},
		},
	}
	want := api.Policy{
		Tools: &api.ToolsPolicy{
			Allowed: []string{"conn:fs:read", "conn:pets:list", "shell"},
			Denied:  []string{"conn:crm:create_*", "tool:conn:pets:delete", "mcp_like:x"},
		},
		Approval: &api.ApprovalPolicy{
			RequiresHumanApproval: &yes,
			EscalationRules:       []string{"conn:pets:*", "send_email"},
			Approvers:             []string{"user:a"},
			ApproversByTool: map[string][]string{
				"conn:crm:create_*": {"user:b", "user:a"},
				"send_email":        {},
			},
		},
	}
	got := ConnPolicyNames(carried)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("renamed\n got %+v %+v\nwant %+v %+v", *got.Tools, *got.Approval, *want.Tools, *want.Approval)
	}
	if again := ConnPolicyNames(got); !reflect.DeepEqual(again, want) {
		t.Errorf("a second pass changed it: %+v %+v", *again.Tools, *again.Approval)
	}
	if carried.Tools.Denied[0] != "mcp:crm:create_*" || len(carried.Approval.ApproversByTool) != 3 {
		t.Error("the carried policy itself was changed")
	}

	open := ConnPolicyNames(api.Policy{Tools: &api.ToolsPolicy{Denied: []string{"mcp:a:b"}}})
	if open.Tools.Allowed != nil || open.Approval != nil {
		t.Errorf("an absent allowlist or approval section appeared: %+v", open)
	}
}

// A rule a migration renamed from tool:mcp:<server name>:… still matches the
// tool: a binding restricts by its connection's name as well as its id.
func TestAConnectionToolRuleByServerNameStillMatches(t *testing.T) {
	cfg := &api.RunConfig{Bindings: map[string]api.ToolBinding{
		"crm__create_deal": {Source: "mcp", MCP: &api.MCPBinding{InstanceID: "i1", InstanceName: "crm", RawName: "create_deal"},
			PolicyNames: []string{"conn:i1:create_deal"}, RestrictingNames: []string{"conn:crm:create_deal", "create_deal"}},
	}}
	names := NamesFor(cfg, "crm__create_deal")
	migrated := ConnPolicyNames(api.Policy{Tools: &api.ToolsPolicy{Denied: []string{"mcp:crm:create_*"}}})
	if action, _ := DecideToolPolicy(migrated, "crm__create_deal", names); action != ToolDeny {
		t.Errorf("deny by server name: %v", action)
	}
	held := api.Policy{Approval: &api.ApprovalPolicy{EscalationRules: []string{"conn:crm:create_*"}}}
	if action, _ := DecideToolPolicy(held, "crm__create_deal", names); action != ToolRequireApproval {
		t.Errorf("approval by server name: %v", action)
	}
	if action, _ := DecideToolPolicy(held, "crm__list_deals", NamesFor(cfg, "crm__list_deals")); action != ToolAllow {
		t.Errorf("another tool was held: %v", action)
	}
	// An agent's tick on the connection entry itself is tool:conn:<id>:*.
	entry := api.Policy{Approval: &api.ApprovalPolicy{EscalationRules: []string{"conn:i1:*"}}}
	if action, _ := DecideToolPolicy(entry, "crm__create_deal", names); action != ToolRequireApproval {
		t.Errorf("approval on the whole connection: %v", action)
	}
}

// A policy carried from before the migration meets conn: bindings, and the
// other way round: the match makes both sides one name.
func TestPolicyMatchingMakesKindNamesOne(t *testing.T) {
	conn := ToolNames{Aliases: []string{"conn:i1:push"}}
	old := ToolNames{Aliases: []string{"mcp:i1:push"}}
	for name, c := range map[string]struct {
		p api.Policy
		n ToolNames
	}{
		"old policy, new binding": {api.Policy{Tools: &api.ToolsPolicy{Denied: []string{"mcp:i1:push"}}}, conn},
		"new policy, old binding": {api.Policy{Tools: &api.ToolsPolicy{Denied: []string{"conn:i1:push"}}}, old},
	} {
		if action, _ := DecideToolPolicy(c.p, "push", c.n); action != ToolDeny {
			t.Errorf("%s: %v", name, action)
		}
	}
	p := api.Policy{Approval: &api.ApprovalPolicy{ApproversByTool: map[string][]string{"openapi:i1:*": {"user:a"}}}}
	if got := ApproversForTool(p, "push", conn.Aliases); len(got) != 1 || got[0] != "user:a" {
		t.Errorf("approvers %v", got)
	}
}
