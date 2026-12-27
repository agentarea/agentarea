package domain

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

const (
	// toolListChars is how much the tools in the model's list may weigh, about 10k tokens:
	// every model call carries them.
	toolListChars = 30000
	// toolCatalogChars bounds the names of the tools left out of it, which the prompt carries.
	toolCatalogChars = 16000
	// loadedToolsChars bounds what one load_tools answers, which stays in the conversation.
	loadedToolsChars = 24000
)

// SetTools gives the run its tools from sources. While the list weighs more than every
// model call should carry, the heaviest connection or platform toolset leaves it whole and
// is reached on demand. The bindings stay, so its calls are decided and made as before.
func SetTools(cfg *api.RunConfig, sources []api.ToolSource) {
	total := 0
	weight := map[string]int{}
	for _, t := range DisclosedTools(cfg, cfg.Tools) {
		weight[t.Name] = len(t.Name) + len(t.Description) + len(jsonText(t.Parameters))
		total += weight[t.Name]
	}
	var out, may []api.ToolSource
	weightOf := func(s api.ToolSource) (n int) {
		for _, t := range s.Tools {
			n += weight[t.Name]
		}
		return n
	}
	for _, s := range sources {
		s.Tools = DisclosedTools(cfg, s.Tools)
		switch {
		case len(s.Tools) == 0:
		case s.OnDemand:
			out = append(out, s)
			total -= weightOf(s)
		case s.Kind != api.SourceBuiltin:
			may = append(may, s)
		}
	}
	slices.SortStableFunc(may, func(a, b api.ToolSource) int { return weightOf(b) - weightOf(a) })
	for _, s := range may {
		if total <= toolListChars {
			break
		}
		out = append(out, s)
		total -= weightOf(s)
	}
	if len(out) == 0 {
		return
	}
	slices.SortStableFunc(out, func(a, b api.ToolSource) int { return strings.Compare(a.Name, b.Name) })
	cfg.OnDemand = out
	cfg.Tools = slices.DeleteFunc(slices.Clone(cfg.Tools), func(t api.ToolDefinition) bool {
		_, held := OnDemandTool(cfg, t.Name)
		return held
	})
}

// OnDemandTool is the tool of that name the agent has on demand.
func OnDemandTool(cfg *api.RunConfig, name string) (api.ToolDefinition, bool) {
	for _, s := range cfg.OnDemand {
		for _, t := range s.Tools {
			if t.Name == name {
				return t, true
			}
		}
	}
	return api.ToolDefinition{}, false
}

// OnDemandCatalog is how the system prompt names the tools on demand: with as much of each
// description as fits, then without, then the first of each source.
func OnDemandCatalog(sources []api.ToolSource) string {
	if len(sources) == 0 {
		return ""
	}
	head := "\n\n## Tools on demand\n\nYou also have the tools below. They are not in your tool list, which keeps it short: " +
		"read the parameters of those you need with " + ToolLoadTools + ", several at once, then call each with " + ToolCallTool + "."
	for _, chars := range []int{120, 60, 0} {
		if text := catalogOf(sources, chars, -1); len(text) <= toolCatalogChars {
			return head + text
		}
	}
	return head + " The list is cut: find the rest with the query of " + ToolLoadTools + "." +
		catalogOf(sources, 0, max(1, toolCatalogChars/len(sources)/50))
}

// catalogOf lists the tools of each source, at most limit of them unless it is negative.
func catalogOf(sources []api.ToolSource, descChars, limit int) string {
	var b strings.Builder
	for _, s := range sources {
		b.WriteString("\n\n### " + s.Name)
		if d := oneLine(s.Description, 200); d != "" {
			b.WriteString(": " + d)
		}
		for i, t := range s.Tools {
			if i == limit {
				fmt.Fprintf(&b, "\n- ... %d more", len(s.Tools)-limit)
				break
			}
			b.WriteString("\n- " + t.Name)
			if d := oneLine(t.Description, descChars); d != "" {
				b.WriteString(": " + d)
			}
		}
	}
	return b.String()
}

// oneLine is the first line of s, at most limit characters of it.
func oneLine(s string, limit int) string {
	if limit <= 0 {
		return ""
	}
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > limit {
		return strings.TrimSpace(string(r[:limit])) + "..."
	}
	return s
}

// ToolDeclaration is a tool as load_tools shows it.
func ToolDeclaration(t api.ToolDefinition) string {
	return "## " + t.Name + "\n" + strings.TrimSpace(t.Description) + "\nParameters (JSON Schema): " + jsonText(t.Parameters)
}

// jsonText is v as plain JSON: whole numbers whole, nothing escaped for HTML.
func jsonText(v any) string {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "{}"
	}
	return strings.TrimSpace(b.String())
}

// LoadTools answers load_tools: the declarations of the tools named and of those whose
// name or description has every word of query, as many as fit; without either, the list.
func LoadTools(sources []api.ToolSource, names []string, query string) (text string, matched, unknown []string) {
	if len(names) == 0 && strings.TrimSpace(query) == "" {
		return strings.TrimSpace(OnDemandCatalog(sources)), nil, nil
	}
	index := map[string]api.ToolDefinition{}
	words := strings.Fields(strings.ToLower(query))
	var found []string
	for _, s := range sources {
		for _, t := range s.Tools {
			index[t.Name] = t
			about := strings.ToLower(s.Name + " " + t.Name + " " + t.Description)
			if len(words) > 0 && !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(about, w) }) {
				found = append(found, t.Name)
			}
		}
	}
	var parts, left []string
	size := 0
	for _, n := range append(slices.Clone(names), found...) {
		t, ok := index[n]
		switch {
		case !ok:
			unknown = append(unknown, n)
			continue
		case slices.Contains(matched, n) || slices.Contains(left, n):
			continue
		}
		d := ToolDeclaration(t)
		if len(parts) > 0 && size+len(d) > loadedToolsChars {
			left = append(left, n)
			continue
		}
		size += len(d)
		parts = append(parts, d)
		matched = append(matched, n)
	}
	if len(parts) > 0 {
		parts = append([]string{"Call these with " + ToolCallTool + "."}, parts...)
	}
	if len(left) > 0 {
		parts = append(parts, "Not shown, too long together; load them separately: "+strings.Join(left[:min(50, len(left))], ", "))
	}
	if len(unknown) > 0 {
		parts = append(parts, "No tool on demand is named "+strings.Join(unknown, ", ")+
			". Use the exact names of the \"Tools on demand\" list, or search with query.")
	}
	if len(parts) == 0 {
		parts = []string{"No tool on demand matches. Try fewer or other words, or call " + ToolLoadTools + " without arguments to see the list."}
	}
	return strings.Join(parts, "\n\n"), matched, unknown
}

// CalledTools are a reply's calls with each call_tool replaced by the call it makes. The
// run, its log and whoever reads them see only the tool itself; call_tool exists between
// the model and WithToolsOnDemand. A call_tool that names no tool stays as it is.
func CalledTools(calls []ToolCall) []ToolCall {
	out := slices.Clone(calls)
	for i, c := range calls {
		var asked map[string]json.RawMessage
		if c.Name != ToolCallTool || json.Unmarshal([]byte(c.Arguments), &asked) != nil {
			continue
		}
		var name string
		if json.Unmarshal(asked["tool_name"], &name) != nil {
			continue
		}
		if name = strings.TrimSpace(name); name == "" || name == ToolCallTool {
			continue
		}
		out[i].Name, out[i].Arguments = name, calledArgs(asked)
	}
	return out
}

// calledArgs are the arguments a call_tool carries, as the model wrote them: 3 stays 3.
// Some models write them as a string, some beside tool_name.
func calledArgs(asked map[string]json.RawMessage) string {
	args, ok := asked["arguments"]
	if !ok {
		beside := map[string]json.RawMessage{}
		for k, v := range asked {
			if k != "tool_name" {
				beside[k] = v
			}
		}
		flat, err := json.Marshal(beside)
		if err != nil {
			return "{}"
		}
		return string(flat)
	}
	var quoted string
	if json.Unmarshal(args, &quoted) == nil {
		args = json.RawMessage(quoted)
	}
	if s := strings.TrimSpace(string(args)); s != "" && s != "null" {
		return s
	}
	return "{}"
}

// WithToolsOnDemand is the conversation as a model with tools on demand reads it: the
// catalog in its system prompt before the agent's role, and each call of a tool its list does not have made
// through call_tool, whenever and however it was made.
func WithToolsOnDemand(messages []ModelMessage, tools []api.ToolDefinition, catalog string) []ModelMessage {
	if catalog == "" {
		return messages
	}
	listed := map[string]bool{}
	for _, t := range tools {
		listed[t.Name] = true
	}
	wrapped := func(name string) bool { return name != "" && !listed[name] && !ControlFlowTool(name) }
	out := slices.Clone(messages)
	for i, m := range out {
		if m.Role == "tool" && wrapped(m.Name) {
			out[i].Name = ToolCallTool
		}
		if !slices.ContainsFunc(m.ToolCalls, func(c ToolCall) bool { return wrapped(c.Name) }) {
			continue
		}
		out[i].ToolCalls = slices.Clone(m.ToolCalls)
		for j, c := range m.ToolCalls {
			if wrapped(c.Name) {
				out[i].ToolCalls[j].Name, out[i].ToolCalls[j].Arguments = ToolCallTool, callToolArgs(c)
			}
		}
	}
	if at := slices.IndexFunc(out, func(m ModelMessage) bool { return m.Role == "system" }); at >= 0 {
		out[at].Content = withToolCatalog(out[at].Content, catalog)
		return out
	}
	return append([]ModelMessage{{Role: "system", Content: strings.TrimSpace(catalog)}}, out...)
}

// withToolCatalog puts the catalog where the platform's part of the prompt ends, before the agent's role;
// a prompt without that heading takes it at its end.
func withToolCatalog(prompt, catalog string) string {
	platform, role, ok := strings.Cut(prompt, "\n\n"+roleHeading+"\n\n")
	if !ok {
		return prompt + catalog
	}
	return platform + catalog + "\n\n" + roleHeading + "\n\n" + role
}

func callToolArgs(c ToolCall) string {
	args := json.RawMessage(c.Arguments)
	if strings.TrimSpace(c.Arguments) == "" {
		args = json.RawMessage("{}")
	} else if !json.Valid(args) {
		args = json.RawMessage(jsonText(map[string]any{"invalid": c.Arguments}))
	}
	return jsonText(struct {
		Tool string          `json:"tool_name"`
		Args json.RawMessage `json:"arguments"`
	}{c.Name, args})
}

// MissingArgs are the arguments t requires that args leaves out.
func MissingArgs(t api.ToolDefinition, args map[string]any) []string {
	var required []string
	switch list := t.Parameters["required"].(type) {
	case []any:
		for _, v := range list {
			if s, ok := v.(string); ok {
				required = append(required, s)
			}
		}
	case []string:
		required = list
	}
	var missing []string
	for _, name := range required {
		if _, ok := args[name]; !ok {
			missing = append(missing, name)
		}
	}
	return missing
}

// LoadToolsTool reads the parameters of tools on demand.
func LoadToolsTool() api.ToolDefinition {
	return api.ToolDefinition{
		Name: ToolLoadTools,
		Description: "Read the full description and parameters of tools listed under \"Tools on demand\", before you call them with " +
			ToolCallTool + ". Load all you expect to need in one call; without arguments it returns the list itself.",
		Parameters: obj{
			"type": "object",
			"properties": obj{
				"tool_names": obj{"type": "array", "items": obj{"type": "string"}, "description": "Exact names from the list."},
				"query":      obj{"type": "string", "description": "Instead of names: words the tool's name or description has, e.g. \"create issue\"."},
			},
		},
	}
}

// CallToolTool calls a tool on demand, so the model's tool list never changes and the
// provider's cache of the conversation stays good.
func CallToolTool() api.ToolDefinition {
	return api.ToolDefinition{
		Name: ToolCallTool,
		Description: "Call a tool listed under \"Tools on demand\". Read its parameters with " + ToolLoadTools +
			" first. Several calls may be made in one turn.",
		Parameters: obj{
			"type": "object",
			"properties": obj{
				"tool_name": obj{"type": "string", "description": "Exact name of the tool."},
				"arguments": obj{"type": "object", "description": "The tool's own arguments, as its parameters describe them.", "additionalProperties": true},
			},
			"required": []any{"tool_name", "arguments"},
		},
	}
}
