package domain

import (
	"regexp"
	"slices"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

// kindToolName is a connection's tool named by its kind: mcp:… or openapi:…,
// with or without the rule's tool: prefix.
var kindToolName = regexp.MustCompile(`^(tool:)?(mcp|openapi):`)

// ConnPolicyNames is p with every connection tool name written by its kind
// (mcp:<connection>:<tool>, openapi:<connection>:<tool>) written as the one
// name, conn:<connection>:<tool> (ADR-0071). Migrations 00025 and 00027
// renamed every stored name, but the policy a run decides by is the one in its
// workflow state: set from the workflow input at start, replaced only by the
// snapshot a continuation re-reads, and passed from there to each tool
// activity. A run started before 00025 (a blocked one waits indefinitely)
// still holds per-kind names there and may hold per-kind bindings, while a
// continuation brings in conn: ones; without this, its deny and approval
// rules would match nothing and fail open. DecideToolPolicy and
// ApproversForTool apply it to both sides of every match instead of rewriting
// workflow state: it is a pure function of its input and reads no history,
// so a replay of any history decides as the first run did. Applying it twice
// gives the same result, and it does not change p.
//
// Delete once no run started before migration 00025 can still be live: no
// task created before it is pending, submitted, running, blocked or paused,
// that is once this counts 0 in every deployment:
//
//	SELECT count(*) FROM tasks t, goose_db_version v
//	WHERE v.version_id = 25 AND v.is_applied AND t.created_at < v.tstamp
//	  AND t.status NOT IN ('completed', 'failed', 'cancelled', 'canceled', 'terminated');
func ConnPolicyNames(p api.Policy) api.Policy {
	if p.Tools != nil {
		t := *p.Tools
		t.Allowed, t.Denied = connNames(t.Allowed), connNames(t.Denied)
		p.Tools = &t
	}
	if p.Approval != nil {
		a := *p.Approval
		a.EscalationRules = connNames(a.EscalationRules)
		if a.ApproversByTool != nil {
			keys := make([]string, 0, len(a.ApproversByTool))
			for k := range a.ApproversByTool {
				keys = append(keys, k)
			}
			slices.Sort(keys)
			byTool := make(map[string][]string, len(keys))
			for _, k := range keys {
				name := connName(k)
				for _, who := range a.ApproversByTool[k] {
					if !slices.Contains(byTool[name], who) {
						byTool[name] = append(byTool[name], who)
					}
				}
				if byTool[name] == nil {
					byTool[name] = []string{}
				}
			}
			a.ApproversByTool = byTool
		}
		p.Approval = &a
	}
	return p
}

func connName(n string) string { return kindToolName.ReplaceAllString(n, "${1}conn:") }

// ConnToolNames is ConnPolicyNames for a binding's own names of its tool.
// Delete with it.
func ConnToolNames(names []string) []string { return connNames(names) }

// connNames is n with its names written as ConnToolNames writes them.
func (n ToolNames) connNames() ToolNames {
	n.Aliases, n.Restricting = connNames(n.Aliases), connNames(n.Restricting)
	return n
}

// connNames keeps nil nil: an absent allowlist allows every tool, an empty one none.
func connNames(names []string) []string {
	if names == nil {
		return nil
	}
	out := make([]string, 0, len(names))
	for _, n := range names {
		if n = connName(n); !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}
