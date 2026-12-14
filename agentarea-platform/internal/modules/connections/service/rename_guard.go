package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/toolname"
	governanceapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/governance/api"
)

// renameOf is the connection's name and the one the patch gives it; renamed
// is false when the patch leaves the name as it is.
func renameOf(it Item, mcp InstancePatchIn, openapi ConnectionPatch) (old, next string, renamed bool) {
	switch {
	case it.Instance != nil && mcp.Name != nil:
		old, next = it.Instance.Instance.Name, *mcp.Name
	case it.API != nil && openapi.NameSet:
		old, next = it.API.Connection.Name, openapi.Name
	default:
		return "", "", false
	}
	return old, next, old != next
}

// namesConnection reports whether a rule's tool value reaches a connection
// through its name: conn:<name>:<tool> and mcp__<label>__<tool> narrow an MCP
// server's tools, the bare name an API connection's (runtools.go,
// OpenAPIToolNames). The value may be an fnmatch pattern.
func namesConnection(tool, name string) bool {
	if name == "" {
		return false
	}
	match := func(n, pattern string) bool { return governanceapi.AnyNameMatches([]string{n}, []string{pattern}) }
	// conn:<connection>:<tool>: the connection segment against the name.
	if rest, ok := strings.CutPrefix(tool, "conn:"); ok {
		if i := strings.LastIndex(rest, ":"); i >= 0 && match(name, rest[:i]) {
			return true
		}
	}
	// mcp__<label>__<tool>: the label segment against the name's label.
	if parts := strings.SplitN(tool, toolname.NSSep, 3); len(parts) == 3 && parts[0] == "mcp" && match(toolname.ServerLabel(name), parts[1]) {
		return true
	}
	// The bare name, or a pattern over a whole name ("conn:Pets*").
	for _, n := range []string{name, toolname.ToolTarget(name, "x"), toolname.QualifyMCPToolName(name, "x")} {
		if match(n, tool) {
			return true
		}
	}
	return false
}

// RenameOrphans are the rules that name the connection by old and would no
// longer once it is called next: renaming would silently drop them.
func RenameOrphans(old, next string, rules []governanceapi.ToolRuleRef) []governanceapi.ToolRuleRef {
	var out []governanceapi.ToolRuleRef
	for _, r := range rules {
		if namesConnection(r.Tool, old) && !namesConnection(r.Tool, next) {
			out = append(out, r)
		}
	}
	return out
}

// checkRename fails closed: a rename is refused (409) while an enabled deny
// or approval rule (escalation, approvers by tool) names the connection by its
// current name, and when those rules cannot be read.
func (s *Service) checkRename(ctx context.Context, c authn.Caller, it Item, mcp InstancePatchIn, openapi ConnectionPatch) error {
	old, next, renamed := renameOf(it, mcp, openapi)
	if !renamed {
		return nil
	}
	if s.d.RuleRefs == nil {
		return &domain.Unavailable{Msg: "Renaming a connection is not available: its policy rules cannot be read"}
	}
	rules, err := s.d.RuleRefs.RestrictingToolRules(ctx, c)
	if err != nil {
		return err
	}
	orphans := RenameOrphans(old, next, rules)
	if len(orphans) == 0 {
		return nil
	}
	parts := make([]string, len(orphans))
	for i, r := range orphans {
		parts[i] = fmt.Sprintf("%s rule %s on tool:%s (%s %s)", r.Effect, r.ID, r.Tool, r.SubjectType, r.SubjectID)
	}
	return &domain.Linked{Msg: fmt.Sprintf("%q can't be renamed: these policies name it and would stop applying: %s. Change or remove them first.",
		old, strings.Join(parts, "; "))}
}
