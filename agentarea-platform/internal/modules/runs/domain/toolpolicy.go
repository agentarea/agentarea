package domain

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

// ToolAction is the verdict of the tool-call policy decision.
type ToolAction string

const (
	ToolAllow           ToolAction = "allow"
	ToolDeny            ToolAction = "deny"
	ToolRequireApproval ToolAction = "require_approval"
)

// Workflow built-in tool names (agentarea_governance.domain.tool_calls).
const (
	ToolCompletion       = "completion"
	ToolTaskComplete     = "task_complete"
	ToolRequestUserInput = "request_user_input"
	ToolRecallHistory    = "recall_history"
	ToolReadFile         = "read_file"
	ToolActivateSkill    = "activate_skill"
	ToolLoadTools        = "load_tools"
	ToolCallTool         = "call_tool"
	ToolWait             = "wait"
)

// StepCallName names a step's subtask in its events, and its approval.
const StepCallName = "task_step"

// FilesToolset is the code toolset of the task's files; read_file runs on its caller.
const FilesToolset = "agentarea/files"

// ShellToolset is the code toolset of the task's sandbox shell.
const ShellToolset = "agentarea/shell"

// IsShellCommand reports a binding that runs a shell command in the task's sandbox.
func IsShellCommand(b api.ToolBinding) bool {
	return b.Source == "code" && b.Code != nil && b.Code.Namespace == ShellToolset && b.Code.Method == "bash"
}

// Unmetered reports a call that does not consume the tool-call quota.
func Unmetered(name string) bool { return name == ToolCompletion || name == ToolTaskComplete }

// ControlFlowTool reports a workflow tool policy never gates.
func ControlFlowTool(name string) bool {
	switch name {
	case ToolCompletion, ToolTaskComplete, ToolRequestUserInput, ToolRecallHistory, ToolReadFile,
		ToolActivateSkill, ToolLoadTools, ToolCallTool, ToolWait:
		return true
	}
	return false
}

// ReadFileBinding is how the built-in read_file reaches the file toolset's caller.
func ReadFileBinding() api.ToolBinding {
	return api.ToolBinding{Source: "code", Code: &api.CodeBinding{Namespace: FilesToolset, Method: ToolReadFile}}
}

// IsReadFile reports a call of the built-in read_file, which policy never gates.
func IsReadFile(tool string, b api.ToolBinding) bool {
	return tool == ToolReadFile && b.Source == "code" && b.Code != nil && b.Code.Namespace == FilesToolset && b.Code.Method == ToolReadFile
}

// MeteredToolCallCount counts the calls that consume the governed quota.
func MeteredToolCallCount(names []string) int {
	n := 0
	for _, name := range names {
		if !Unmetered(name) {
			n++
		}
	}
	return n
}

// ToolNames are a model-facing tool's names for the PDP: Aliases may satisfy
// an allowlist and narrow, Restricting may only deny or hold for approval.
type ToolNames struct {
	Aliases     []string
	Restricting []string
	NameAllows  bool
}

// DelegateToolName turns an agent name into its delegation tool name.
func DelegateToolName(agentName string) string {
	s := regexp.MustCompile(`[^a-zA-Z0-9_]`).ReplaceAllString(agentName, "_")
	s = strings.Trim(regexp.MustCompile(`_+`).ReplaceAllString(s, "_"), "_")
	if s == "" || (s[0] >= '0' && s[0] <= '9') {
		s = "agent_" + s
	}
	return "delegate_to_" + s
}

// NamesFor gives every name a policy rule may give a tool (tool_policy_names).
// A connection's tool is allowed only by its connection's id; a delegate only
// by its agent.
func NamesFor(cfg *api.RunConfig, tool string) ToolNames {
	configNames := configAliases(cfg, tool)
	if b, ok := cfg.Bindings[tool]; ok && b.Source != "code" {
		restricting := dedupeExcept(append(slices.Clone(b.RestrictingNames), configNames...), append(slices.Clone(b.PolicyNames), tool))
		return ToolNames{Aliases: slices.Clone(b.PolicyNames), Restricting: restricting, NameAllows: false}
	}
	if d, ok := cfg.Delegates[tool]; ok && d.Saved != nil {
		return WorkNames(d.Saved.Work)
	} else if ok {
		var aliases []string
		if d.AgentID != "" {
			aliases = []string{"agent:" + d.AgentID}
		}
		return ToolNames{Aliases: aliases, Restricting: configNames, NameAllows: false}
	}
	if b, ok := cfg.Bindings[tool]; ok {
		return ToolNames{Aliases: slices.Clone(b.PolicyNames), Restricting: dedupeExcept(append(slices.Clone(b.RestrictingNames), configNames...), []string{tool}), NameAllows: true}
	}
	return ToolNames{Restricting: configNames, NameAllows: true}
}

// WorkNames are the names a policy rule may give a saved task or a step of a task: task:<id> of the
// saved task, and agent:<id> of the agent that does it. A rule on the agent narrows its saved tasks
// too, but allowing the agent does not allow each of them.
func WorkNames(work api.TaskStep) ToolNames {
	agent := "agent:" + work.AgentID
	if work.DefinitionID == "" {
		return ToolNames{Aliases: []string{agent}}
	}
	return ToolNames{Aliases: []string{"task:" + work.DefinitionID}, Restricting: []string{agent}}
}

// SavedTaskToolName is the tool a saved task is offered as. Names repeat, and one in another
// alphabet leaves nothing of itself, so the task's id tells them apart.
func SavedTaskToolName(name, definitionID string) string {
	s := strings.Trim(regexp.MustCompile(`[^a-zA-Z0-9]+`).ReplaceAllString(name, "_"), "_")
	if len(s) > 32 {
		s = strings.Trim(s[:32], "_")
	}
	id := strings.ReplaceAll(definitionID, "-", "")
	if s != "" {
		s += "_"
	}
	return "run_task_" + strings.ToLower(s) + id[:min(8, len(id))]
}

// canonicalID is a UUID as rules write it, whichever of the forms the API also reads it came in:
// upper case, without dashes, in braces, as a urn.
func canonicalID(id string) string {
	s := strings.ToLower(strings.TrimSpace(id))
	s = strings.ReplaceAll(strings.Trim(strings.TrimPrefix(s, "urn:uuid:"), "{}"), "-", "")
	if len(s) != 32 {
		return id
	}
	return s[:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:]
}

// CallNames are NamesFor of one call: agentarea/task_definitions run is also the saved task it
// names, so a rule on that task holds whichever way an agent runs it.
func CallNames(cfg *api.RunConfig, tool string, args map[string]any) ToolNames {
	n := NamesFor(cfg, tool)
	b := cfg.Bindings[tool]
	if b.Source != "code" || b.Code == nil || b.Code.Namespace != "agentarea/task_definitions" || b.Code.Method != "run" {
		return n
	}
	if id, _ := args["definition_id"].(string); id != "" {
		n.Restricting = append(slices.Clone(n.Restricting), "task:"+canonicalID(id))
	}
	return n
}

func configAliases(cfg *api.RunConfig, tool string) []string {
	var out []string
	for _, c := range cfg.Agent.Tools {
		switch c.Type {
		case "agent":
			if DelegateToolName(c.Name) == tool {
				out = append(out, c.Name)
			}
		case "code":
			if i := strings.LastIndex(c.Name, "/"); c.Name[i+1:] == tool {
				out = append(out, c.Name)
			}
		case "connection":
			ops := openAPIOperationsFor(c, tool)
			resolved := slices.Contains(cfg.OpenAPIOperationTools[c.Name], tool)
			if len(ops) == 0 && !resolved {
				continue
			}
			out = append(out, ops...)
			out = append(out, c.Name)
		}
	}
	return dedupeExcept(out, []string{tool})
}

func openAPIOperationsFor(c api.ToolConfig, tool string) []string {
	re := regexp.MustCompile(`[^a-zA-Z0-9_-]`)
	var ops []string
	for _, op := range c.Settings.AllowedTools {
		if re.ReplaceAllString(op, "_") == tool {
			ops = append(ops, op)
		}
	}
	return ops
}

func dedupeExcept(names, except []string) []string {
	var out []string
	for _, n := range names {
		if n == "" || slices.Contains(except, n) || slices.Contains(out, n) {
			continue
		}
		out = append(out, n)
	}
	return out
}

// DecideToolPolicy is the task-policy part of the tool PDP (decide_tool_policy):
// default allow, then denied, the allowlist and the approval rules subtract.
func DecideToolPolicy(p api.Policy, tool string, n ToolNames) (ToolAction, string) {
	var names []string
	if n.NameAllows {
		names = append(names, tool)
	}
	names = append(names, n.Aliases...)
	restricting := append(append([]string{tool}, n.Aliases...), n.Restricting...)
	if p.Tools != nil {
		if AnyNameMatches(restricting, p.Tools.Denied) {
			return ToolDeny, fmt.Sprintf("tool '%s' is denied by policy", tool)
		}
		if p.Tools.Allowed != nil && !AnyNameMatches(names, p.Tools.Allowed) {
			return ToolDeny, fmt.Sprintf("tool '%s' is not permitted by the policy allowlist", tool)
		}
	}
	if a := p.Approval; a != nil {
		if (a.RequiresHumanApproval != nil && *a.RequiresHumanApproval) || AnyNameMatches(restricting, a.EscalationRules) {
			return ToolRequireApproval, fmt.Sprintf("tool '%s' requires approval", tool)
		}
	}
	return ToolAllow, "allowed by task policy"
}

// DecideStepPolicy is what the policy says of a step starting. The allowlist is left out: it lists the
// tools the agent may call, and a step is started by the task, not called by its agent.
func DecideStepPolicy(p api.Policy, step api.TaskStep) ToolAction {
	if p.Tools != nil {
		tools := *p.Tools
		tools.Allowed = nil
		p.Tools = &tools
	}
	action, _ := DecideToolPolicy(p, StepCallName, WorkNames(step))
	return action
}

// ToolMatchesAny reports whether a tool name matches any policy pattern (fnmatch).
func ToolMatchesAny(name string, patterns []string) bool {
	for _, p := range patterns {
		if Fnmatch(name, p) {
			return true
		}
	}
	return false
}

// AnyNameMatches reports whether any of a tool's names matches any pattern.
func AnyNameMatches(names, patterns []string) bool {
	for _, n := range names {
		if ToolMatchesAny(n, patterns) {
			return true
		}
	}
	return false
}

// Fnmatch is Python's fnmatch.fnmatch on POSIX: *, ?, [seq] and [!seq], case
// sensitive, with * matching any character including a slash. A pattern that
// does not compile matches nothing.
func Fnmatch(name, pattern string) bool {
	re, err := regexp.Compile(fnmatchRegexp(pattern))
	return err == nil && re.MatchString(name)
}

func fnmatchRegexp(pat string) string {
	var b strings.Builder
	b.WriteString(`(?s)^`)
	rs := []rune(pat)
	for i := 0; i < len(rs); i++ {
		c := rs[i]
		switch c {
		case '*':
			b.WriteString(`.*`)
		case '?':
			b.WriteString(`.`)
		case '[':
			j := i + 1
			if j < len(rs) && rs[j] == '!' {
				j++
			}
			if j < len(rs) && rs[j] == ']' {
				j++
			}
			for j < len(rs) && rs[j] != ']' {
				j++
			}
			if j >= len(rs) {
				b.WriteString(`\[`)
				continue
			}
			stuff := string(rs[i+1 : j])
			i = j
			if strings.HasPrefix(stuff, "!") {
				stuff = "^" + stuff[1:]
			} else if strings.HasPrefix(stuff, "^") {
				stuff = `\` + stuff
			}
			stuff = strings.ReplaceAll(stuff, `\`, `\\`)
			if strings.HasPrefix(stuff, `\\^`) {
				stuff = `\^` + stuff[3:]
			}
			b.WriteString("[" + stuff + "]")
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	b.WriteString(`$`)
	return b.String()
}

// ApproversForTool are the subjects allowed to approve a tool: per-tool
// approvers win, then the global list, then none (any member).
func ApproversForTool(p api.Policy, tool string, aliases []string) []string {
	a := p.Approval
	if a == nil {
		return []string{}
	}
	names := append([]string{tool}, aliases...)
	for _, n := range names {
		if refs := a.ApproversByTool[n]; len(refs) > 0 {
			return slices.Clone(refs)
		}
	}
	keys := make([]string, 0, len(a.ApproversByTool))
	for k := range a.ApproversByTool {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		if refs := a.ApproversByTool[k]; len(refs) > 0 && AnyNameMatches(names, []string{k}) {
			return slices.Clone(refs)
		}
	}
	return append([]string{}, a.Approvers...)
}

// CallerCanApprove: empty approvers lets any member approve; otherwise the
// caller must be listed as user:<id>.
func CallerCanApprove(approvers []string, callerUserID string) bool {
	if len(approvers) == 0 {
		return true
	}
	return callerUserID != "" && slices.Contains(approvers, "user:"+callerUserID)
}

// QuestionsAvailable: request_user_input is offered unless the return route
// cannot ask or policy denies it.
func QuestionsAvailable(p api.Policy, allowQuestions bool) bool {
	var denied []string
	if p.Tools != nil {
		denied = p.Tools.Denied
	}
	return allowQuestions && !ToolMatchesAny(ToolRequestUserInput, denied)
}
