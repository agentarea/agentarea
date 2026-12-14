package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	catalogapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/catalog/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
	governanceapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/governance/api"
)

// A rule names a connection through conn:<name>:<tool>, its MCP tool names
// or its bare name; a rename orphans those that only the old name matches.
func TestRenameOrphans(t *testing.T) {
	rule := func(tool string) governanceapi.ToolRuleRef {
		return governanceapi.ToolRuleRef{ID: tool, Effect: "deny", SubjectType: "workspace", Tool: tool}
	}
	for _, tc := range []struct {
		tool   string
		orphan bool
	}{
		{"conn:Pets:list", true},
		{"conn:Pets:*", true},
		{"conn:Pet?:list", true},
		{"mcp__pets__list", true},
		{"mcp__pets__*", true},
		{"Pets", true},
		{"conn:*:list", false},      // matches either name
		{"conn:Pets*", false},       // so does a prefix of both
		{"conn:Other:list", false},  // another connection
		{"list", false},             // the bare tool name is not the connection's
		{"conn:Pets 2:list", false}, // already the new name
	} {
		got := RenameOrphans("Pets", "Pets 2", []governanceapi.ToolRuleRef{rule(tc.tool)})
		if (len(got) == 1) != tc.orphan {
			t.Errorf("%q: orphaned = %v, want %v", tc.tool, len(got) == 1, tc.orphan)
		}
	}
}

type fixedRuleRefs struct {
	rules []governanceapi.ToolRuleRef
	err   error
}

func (f fixedRuleRefs) RestrictingToolRules(context.Context, authn.Caller) ([]governanceapi.ToolRuleRef, error) {
	return f.rules, f.err
}

// A rename fails closed: refused with 409 and the rules that name the
// connection while any does, refused when the rules cannot be read, and
// done when none names it.
func TestRenameRefusedWhilePoliciesNameTheConnection(t *testing.T) {
	f, _ := unifiedFixture(t)
	ctx := context.Background()
	specID := f.spec(t, catalogapi.MCPSpec{Name: "fs", Cmd: []any{"npx", "fs"}})
	v, err := f.svc.CreateInstance(ctx, f.c, InstanceCreate{Name: "fs", ServerSpecID: specID, JSONSpec: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.MustParse(v.Instance.ID)
	rename := func(name string) error {
		_, err := f.svc.UpdateItem(ctx, f.c, id, InstancePatchIn{Name: &name}, ConnectionPatch{})
		return err
	}

	deny := governanceapi.ToolRuleRef{ID: "r1", Effect: "deny", SubjectType: "agent", SubjectID: "a1", Tool: "conn:fs:write"}
	f.svc.d.RuleRefs = fixedRuleRefs{rules: []governanceapi.ToolRuleRef{deny}}
	var linked *domain.Linked
	if err := rename("files"); !errors.As(err, &linked) || !strings.Contains(linked.Msg, "deny rule r1 on tool:conn:fs:write (agent a1)") {
		t.Fatalf("rename under a deny rule: %v", err)
	}
	f.svc.d.RuleRefs = fixedRuleRefs{err: errors.New("graph down")}
	if err := rename("files"); err == nil {
		t.Fatal("a rename went through with the rules unread")
	}
	f.svc.d.RuleRefs = nil
	var un *domain.Unavailable
	if err := rename("files"); !errors.As(err, &un) {
		t.Fatalf("rename without the rules port: %v", err)
	}

	f.svc.d.RuleRefs = fixedRuleRefs{rules: []governanceapi.ToolRuleRef{{ID: "r2", Effect: "deny", Tool: "conn:other:write"}}}
	it, err := f.svc.UpdateItem(ctx, f.c, id, InstancePatchIn{Name: new("files")}, ConnectionPatch{})
	if err != nil || it.Instance.Instance.Name != "files" {
		t.Fatalf("rename with no rule naming it: %+v %v", it.Instance, err)
	}
	// A patch that keeps the name reads no rules at all.
	f.svc.d.RuleRefs = nil
	if _, err := f.svc.UpdateItem(ctx, f.c, id, InstancePatchIn{Name: new("files")}, ConnectionPatch{}); err != nil {
		t.Fatalf("same name: %v", err)
	}
}
