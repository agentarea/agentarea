package domain

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

// CodeToolset is the code toolset whose one tool runs a script over the agent's connections.
const CodeToolset = "agentarea/code"

// Bounds of one script over all its rounds: its tool calls, the bytes their answers take
// together, and the characters of their arguments, which the run's history carries.
const (
	MaxCodeCalls       = 200
	MaxCodeAnswerBytes = 16 << 20
	MaxCodeArgsChars   = 4 << 20
)

// codeCatalogChars is how much of the code tool's description its catalog may take.
const codeCatalogChars = 12000

// IsCode reports a binding that runs an agent's script.
func IsCode(b api.ToolBinding) bool {
	return b.Source == "code" && b.Code != nil && b.Code.Namespace == CodeToolset
}

// MoveToCode gives an agent that has the code tool its connections through it: their
// tools leave the model's list, the searchable pool and the tool sources, and become
// methods a script calls. A tool that opens an app in the conversation stays a tool of
// its own. The bindings stay, so each call is decided and made as before.
func MoveToCode(cfg *api.RunConfig) {
	at := slices.IndexFunc(cfg.Tools, func(t api.ToolDefinition) bool { return IsCode(cfg.Bindings[t.Name]) })
	if at < 0 {
		return
	}
	name := cfg.Tools[at].Name
	moved := map[string]bool{}
	var catalog []codeEntry
	providers := cfg.ToolProviders[:0:0]
	for _, p := range cfg.ToolProviders {
		if p.Namespace == "" {
			providers = append(providers, p)
			continue
		}
		var kept, taken []api.ToolDefinition
		for _, t := range p.Tools {
			if b := cfg.Bindings[t.Name]; b.MCP != nil && b.MCP.OpensApp != "" {
				kept = append(kept, t)
			} else {
				taken = append(taken, t)
				moved[t.Name] = true
			}
		}
		if len(kept) > 0 {
			rest := p
			rest.Tools = kept
			providers = append(providers, rest)
		}
		if ns, entries := codeNamespace(cfg, p, taken); len(entries) > 0 {
			cfg.Code = append(cfg.Code, ns)
			catalog = append(catalog, entries...)
		}
	}
	describe := func(ts []api.ToolDefinition) []api.ToolDefinition {
		out := make([]api.ToolDefinition, 0, len(ts))
		for _, t := range ts {
			switch {
			case moved[t.Name], t.Name == name && len(cfg.Code) == 0:
			case t.Name == name:
				t.Description += codeCatalog(cfg.Code, catalog)
				out = append(out, t)
			default:
				out = append(out, t)
			}
		}
		return out
	}
	cfg.Tools = describe(cfg.Tools)
	cfg.SearchableTools = slices.DeleteFunc(slices.Clone(cfg.SearchableTools), func(t api.SearchableTool) bool { return moved[t.Name] })
	cfg.ToolProviders = providers[:0]
	for _, p := range providers {
		if p.Tools = describe(p.Tools); len(p.Tools) > 0 {
			cfg.ToolProviders = append(cfg.ToolProviders, p)
		}
	}
}

// CodeOffers reports a tool the agent's scripts may call.
func CodeOffers(cfg *api.RunConfig, tool string) bool {
	return slices.ContainsFunc(cfg.Code, func(ns api.CodeNamespace) bool {
		return slices.ContainsFunc(ns.Tools, func(t api.CodeTool) bool { return t.Tool == tool })
	})
}

// codeEntry is a tool in the catalog, by its short declaration.
type codeEntry struct{ namespace, method, short string }

var notIdentifier = regexp.MustCompile(`[^A-Za-z0-9_$]`)

func identifier(s string) string {
	s = notIdentifier.ReplaceAllString(s, "_")
	if s == "" || (s[0] >= '0' && s[0] <= '9') {
		s = "_" + s
	}
	return s
}

func codeNamespace(cfg *api.RunConfig, p api.ToolProvider, tools []api.ToolDefinition) (api.CodeNamespace, []codeEntry) {
	ns := api.CodeNamespace{Name: identifier(p.Namespace)}
	var entries []codeEntry
	used := map[string]bool{}
	for _, t := range tools {
		action, _ := DecideToolPolicy(cfg.Policy, t.Name, NamesFor(cfg, t.Name))
		if action == ToolDeny {
			continue
		}
		method := identifier(strings.TrimPrefix(t.Name, "mcp__"+p.Name+"__"))
		for base, n := method, 2; used[method]; n++ {
			method = fmt.Sprintf("%s_%d", base, n)
		}
		used[method] = true
		note := firstLine(t.Description, 200)
		if action == ToolRequireApproval {
			note = strings.TrimSpace("needs a person's approval; " + note)
		}
		call := "tools." + ns.Name + "." + method
		full := call + "(" + argsType(t.Parameters, true) + "): Promise<any>"
		short := method + "(" + argsType(t.Parameters, false) + ")"
		if note != "" {
			full += " // " + note
			short += " // " + firstLine(note, 100)
		}
		ns.Tools = append(ns.Tools, api.CodeTool{Method: method, Tool: t.Name, Type: full})
		entries = append(entries, codeEntry{namespace: ns.Name, method: method, short: short})
	}
	return ns, entries
}

// codeCatalog lists what a script can call: every declaration when they fit, else the
// names, else how many there are.
func codeCatalog(spaces []api.CodeNamespace, entries []codeEntry) string {
	render := func(line func(e codeEntry) string, sep string) string {
		var b strings.Builder
		for _, ns := range spaces {
			fmt.Fprintf(&b, "\n\ntools.%s (%d)\n", ns.Name, len(ns.Tools))
			first := true
			for _, e := range entries {
				if e.namespace != ns.Name {
					continue
				}
				if !first {
					b.WriteString(sep)
				}
				first = false
				b.WriteString(line(e))
			}
		}
		return b.String()
	}
	if s := render(func(e codeEntry) string { return e.short }, "\n"); len(s) <= codeCatalogChars {
		return "\n\n## Methods, each returning a promise" + s
	}
	const read = "\n\n## Methods; read the declarations of those you need with describe(\"words\") before calling them"
	if s := render(func(e codeEntry) string { return e.method }, ", "); len(s) <= codeCatalogChars {
		return read + s
	}
	var b strings.Builder
	b.WriteString(read)
	for _, ns := range spaces {
		names := make([]string, 0, 20)
		for _, t := range ns.Tools[:min(20, len(ns.Tools))] {
			names = append(names, t.Method)
		}
		fmt.Fprintf(&b, "\ntools.%s (%d): %s, ...", ns.Name, len(ns.Tools), strings.Join(names, ", "))
	}
	return b.String()
}

func firstLine(s string, limit int) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = strings.TrimSpace(s[:i])
	}
	if r := []rune(s); len(r) > limit {
		return strings.TrimSpace(string(r[:limit])) + "..."
	}
	return s
}

// argsType is a tool's one parameter; with notes, properties carry their descriptions.
func argsType(schema map[string]any, notes bool) string {
	w := tsWriter{root: schema, notes: notes, depth: 4}
	if !notes {
		w.depth = 2
	}
	props, _ := schema["properties"].(map[string]any)
	t := w.typeOf(schema, 0)
	if notes && len(t) > maxTypeChars {
		return argsType(schema, false)
	}
	switch {
	case len(props) == 0 && (t == "Record<string, any>" || t == "{}" || t == "any"):
		if schema["additionalProperties"] == nil || schema["additionalProperties"] == false {
			return ""
		}
		return "args?: Record<string, any>"
	case len(requiredOf(schema)) == 0:
		return "args?: " + t
	}
	return "args: " + t
}

func requiredOf(schema map[string]any) map[string]bool {
	out := map[string]bool{}
	switch list := schema["required"].(type) {
	case []any:
		for _, v := range list {
			if s, ok := v.(string); ok {
				out[s] = true
			}
		}
	case []string:
		for _, s := range list {
			out[s] = true
		}
	}
	return out
}

// maxTypeNesting ends a schema that refers to itself; maxTypeChars is the longest
// declaration written with its notes and nested objects.
const (
	maxTypeNesting = 12
	maxTypeChars   = 3000
)

// tsWriter writes a JSON Schema as a TypeScript type, objects depth levels deep; what it
// cannot say is any. nested counts the schemas around the one being written.
type tsWriter struct {
	root   map[string]any
	notes  bool
	depth  int
	nested int
}

func (w tsWriter) typeOf(v any, depth int) string {
	s, ok := v.(map[string]any)
	if w.nested++; !ok || w.nested > maxTypeNesting {
		return "any"
	}
	if ref, ok := s["$ref"].(string); ok {
		return w.typeOf(w.resolve(ref), depth)
	}
	if c, ok := s["const"]; ok {
		return literal(c)
	}
	if list, ok := s["enum"].([]any); ok && len(list) > 0 {
		if len(list) > 30 {
			return "string"
		}
		parts := make([]string, len(list))
		for i, x := range list {
			parts[i] = literal(x)
		}
		return strings.Join(parts, " | ")
	}
	for _, k := range []string{"anyOf", "oneOf"} {
		if list, ok := s[k].([]any); ok && len(list) > 0 {
			return w.join(list, " | ", depth)
		}
	}
	if list, ok := s["allOf"].([]any); ok && len(list) > 0 {
		return w.join(list, " & ", depth)
	}
	switch t := s["type"].(type) {
	case []any:
		var parts []string
		for _, one := range t {
			name, _ := one.(string)
			parts = appendNew(parts, w.named(name, s, depth))
		}
		return strings.Join(parts, " | ")
	case string:
		return w.named(t, s, depth)
	}
	if _, ok := s["properties"]; ok {
		return w.named("object", s, depth)
	}
	return "any"
}

func (w tsWriter) join(list []any, sep string, depth int) string {
	var parts []string
	for _, x := range list {
		parts = appendNew(parts, w.typeOf(x, depth))
	}
	if slices.Contains(parts, "any") {
		return "any"
	}
	return strings.Join(parts, sep)
}

func appendNew(list []string, s string) []string {
	if slices.Contains(list, s) {
		return list
	}
	return append(list, s)
}

func (w tsWriter) named(name string, s map[string]any, depth int) string {
	switch name {
	case "string", "boolean", "null":
		return name
	case "integer", "number":
		return "number"
	case "array":
		item := w.typeOf(s["items"], depth)
		if strings.ContainsAny(item, "|&") && !strings.HasPrefix(item, "{") {
			item = "(" + item + ")"
		}
		return item + "[]"
	case "object":
		return w.object(s, depth)
	}
	return "any"
}

func (w tsWriter) object(s map[string]any, depth int) string {
	props, _ := s["properties"].(map[string]any)
	if len(props) == 0 || depth >= w.depth {
		return "Record<string, any>"
	}
	required := requiredOf(s)
	names := make([]string, 0, len(props))
	for n := range props {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool {
		if required[names[i]] != required[names[j]] {
			return required[names[i]]
		}
		return names[i] < names[j]
	})
	parts := make([]string, len(names))
	for i, n := range names {
		key := n
		if notIdentifier.MatchString(n) || n == "" || (n[0] >= '0' && n[0] <= '9') {
			key = literal(n)
		}
		if !required[n] {
			key += "?"
		}
		parts[i] = key + ": " + w.typeOf(props[n], depth+1)
		if p, ok := props[n].(map[string]any); ok && w.notes {
			if d, _ := p["description"].(string); d != "" {
				parts[i] += " /* " + strings.ReplaceAll(firstLine(d, 120), "*/", "* /") + " */"
			}
		}
	}
	return "{ " + strings.Join(parts, "; ") + " }"
}

func (w tsWriter) resolve(ref string) any {
	path, ok := strings.CutPrefix(ref, "#/")
	if !ok {
		return nil
	}
	var at any = w.root
	for _, p := range strings.Split(path, "/") {
		m, ok := at.(map[string]any)
		if !ok {
			return nil
		}
		at = m[strings.NewReplacer("~1", "/", "~0", "~").Replace(p)]
	}
	return at
}

func literal(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "any"
	}
	return string(b)
}
