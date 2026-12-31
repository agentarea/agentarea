package domain

import (
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/api"
)

// ExportSkill is a skill of SkillService.list() with its SKILL.md text when
// the export inlines it.
type ExportSkill struct {
	ID, Name, Slug, SourceType, SourceURL string
	Content                               string
	IsCatalog                             bool
}

// ExportAgentSkill is a skill attached to an agent.
type ExportAgentSkill struct{ ID, Name string }

// ExportTool is one stored tool entry: Name is str(name), HasName false for a missing or null name.
type ExportTool struct {
	Type    any
	Name    string
	HasName bool
	// Files are what agentarea/context lists, nil when it lists none.
	Files []ToolFile
}

// ExportAgent is an agent of AgentService.list() with its skills loaded.
type ExportAgent struct {
	ID, Name, Instruction string
	Tools                 []ExportTool
	Skills                []ExportAgentSkill
}

// ExportMCP is an MCP server instance with its transport spec.
type ExportMCP struct {
	ID, Name string
	// Builtin is a catalog or platform-managed connection: never exported.
	Builtin bool
	// Spec is get_transport_spec_for_instance's result.
	Spec           YAMLMap
	EnvVars        []string
	ContextSigning bool
	// Machine is the name of the machine it runs on; empty for the platform
	// and for a machine a bundle cannot name, which RunOn "machine" marks.
	// RunOn "machines" runs it on any of the workspace's machines.
	Machine string
	RunOn   string
}

// ExportParam is a header or query parameter of an API connection; a secret
// one carries no value.
type ExportParam struct {
	Name   string
	Secret bool
	Value  *string
}

// ExportOpenAPI is an API connection: its spec at SpecURL, or Spec inline.
type ExportOpenAPI struct {
	ID, Name, Description, BaseURL string
	// Builtin is a platform-managed connection: never exported.
	Builtin bool
	SpecURL *string
	// Spec is the stored spec, inlined when there is no SpecURL or SpecURL
	// cannot be shipped as it is.
	Spec any
	// Auth is an auth config (OAuth or API key), which a bundle cannot carry.
	Auth           bool
	Headers, Query []ExportParam
	// Variables are the URL variables, every one a secret.
	Variables []string
}

// ExportTrigger is a trigger of TriggerRepository.list_all().
type ExportTrigger struct {
	ID, Name, Kind, AgentID string
	HasConditions           bool
	// Text is task_parameters["text"], nil when absent.
	Text           any
	Cron, Timezone string
	Enabled        bool
}

// ExportInput is what the export reads.
type ExportInput struct {
	WorkspaceID, WorkspaceSlug, WorkspaceName string
	Skills                                    []ExportSkill
	Agents                                    []ExportAgent
	MCPs                                      []ExportMCP
	OpenAPIs                                  []ExportOpenAPI
	Triggers                                  []ExportTrigger
}

// ExportWarn receives the warnings the export logs for skipped triggers.
type ExportWarn func(msg string, args ...any)

func exportInvalid(format string, args ...any) error {
	return &api.ExportInvalidError{Msg: fmt.Sprintf(format, args...)}
}

type exportSetup struct{ fields []any }

func (s *exportSetup) add(key, label, typ, help string) {
	s.fields = append(s.fields, YAMLMap{{"key", key}, {"label", label}, {"type", typ}, {"required", true}, {"help", help}})
}

// ExportBundle is export_workspace's Bundle(...).model_dump(mode="json", exclude_none=True).
func ExportBundle(in ExportInput, warn ExportWarn) (YAMLMap, error) {
	skills, skillKeys, err := exportSkills(in.Skills)
	if err != nil {
		return nil, err
	}
	setup := &exportSetup{}
	connections, mcpKeys, builtin, err := exportMCPs(in.MCPs, setup, warn)
	if err != nil {
		return nil, err
	}
	apis, apiKeys, apiBuiltin, err := exportOpenAPIs(in.OpenAPIs, setup, warn)
	if err != nil {
		return nil, err
	}
	connections = append(connections, apis...)
	agents, agentKeys, err := exportAgents(in.Agents, skillKeys, mcpKeys, builtin, apiKeys, apiBuiltin, setup)
	if err != nil {
		return nil, err
	}
	automations := exportAutomations(in.Triggers, agentKeys, warn)
	name := in.WorkspaceSlug
	if name == "" {
		name = ExportBundleKey("workspace", in.WorkspaceName, in.WorkspaceID)
	}
	orEmpty := func(v []any) []any {
		if v == nil {
			return []any{}
		}
		return v
	}
	return YAMLMap{
		{"schema_version", "2"},
		{"name", name},
		{"display_name", in.WorkspaceName},
		{"description", ""},
		{"metadata", YAMLMap{{"capabilities", []any{}}}},
		{"setup", orEmpty(setup.fields)},
		{"connections", orEmpty(connections)},
		{"skills", orEmpty(skills)},
		{"agents", orEmpty(agents)},
		{"channels", []any{}},
		{"automations", orEmpty(automations)},
		{"policies", []any{}},
	}, nil
}

func exportSkills(skills []ExportSkill) ([]any, map[string]string, error) {
	var out []any
	keys := map[string]string{}
	for _, s := range skills {
		if s.IsCatalog {
			continue
		}
		ref := s.Slug
		if ref == "" {
			ref = s.Name
		}
		key := ExportBundleKey("skill", ref, s.ID)
		if s.SourceType == "github" && s.SourceURL != "" {
			out = append(out, YAMLMap{{"key", key}, {"name", s.Name}, {"source_type", "github"}, {"source_url", s.SourceURL}})
		} else {
			if s.Content == "" {
				return nil, nil, exportInvalid("skill '%s' is source_type=content but has no content", key)
			}
			out = append(out, YAMLMap{{"key", key}, {"name", s.Name}, {"source_type", "content"}, {"content", s.Content}})
		}
		keys[s.ID] = key
	}
	return out, keys, nil
}

func exportPyStr(v any) string {
	switch x := v.(type) {
	case nil:
		return "None"
	case string:
		return x
	case bool:
		if x {
			return "True"
		}
		return "False"
	case YAMLInt:
		return string(x)
	case YAMLFloat:
		return string(x)
	}
	return fmt.Sprint(v)
}

func exportMCPs(instances []ExportMCP, setup *exportSetup, warn ExportWarn) ([]any, map[string]string, map[string]bool, error) {
	var out []any
	keys := map[string]string{}
	builtin := map[string]bool{}
	for _, inst := range instances {
		if inst.Builtin {
			builtin[inst.ID] = true
			continue
		}
		key := ExportBundleKey("mcp", inst.Name, inst.ID)
		specType, _ := yamlGet(inst.Spec, "type")
		if t, ok := specType.(string); !ok || (t != "command" && t != "docker" && t != "url") {
			return nil, nil, nil, exportInvalid("MCP instance '%s' uses unsupported transport '%s'", inst.Name, exportPyStr(specType))
		}
		name := inst.Name
		ref := func(field, what string) string {
			k := ExportSetupKey(field)
			setup.add(k, name+": "+what, "secret", "Provide "+what+" for "+name+".")
			return "${setup." + k + "}"
		}
		spec := YAMLMap{{"type", specType}}
		for _, f := range []string{"command", "image"} {
			if v, ok := yamlGet(inst.Spec, f); ok {
				spec = append(spec, YAMLItem{f, v})
			}
		}
		if v, ok := yamlGet(inst.Spec, "args"); ok {
			if args, isList := v.([]any); isList {
				spec = append(spec, YAMLItem{"args", ExportTemplateArgs(args, key, ref)})
			}
		}
		if v, ok := yamlGet(inst.Spec, "endpoint_url"); ok {
			if u, isStr := v.(string); isStr {
				if ExportURLCarriesCredentials(u) {
					u = ref(key+"_endpoint_url", "endpoint URL")
				}
				spec = append(spec, YAMLItem{"endpoint_url", u})
			}
		}
		bindings := YAMLMap{}
		bound := map[string]bool{}
		bind := func(name, value string) {
			bindings = append(bindings, YAMLItem{name, value})
			bound[name] = true
		}
		for _, env := range inst.EnvVars {
			if bound[env] {
				bindings.set(env, ref(key+"_"+env, env))
				continue
			}
			bind(env, ref(key+"_"+env, env))
		}
		for _, f := range []string{"environment", "headers"} {
			v, _ := yamlGet(inst.Spec, f)
			values, isMap := v.(YAMLMap)
			if !isMap {
				continue
			}
			plain := YAMLMap{}
			for _, it := range values {
				if bound[it.Key] {
					continue
				}
				var referenced any
				if m, isMap := it.Value.(YAMLMap); isMap {
					referenced, _ = yamlGet(m, "secret_name")
				}
				str, isStr := it.Value.(string)
				switch r, isRef := referenced.(string); {
				case isRef:
					bind(it.Key, "${secret."+r+"}")
				case ExportIsCredentialName(it.Key) || (isStr && ExportValueCarriesCredentials(str)):
					bind(it.Key, ref(key+"_"+it.Key, it.Key))
				default:
					plain.set(it.Key, it.Value)
				}
			}
			if len(plain) > 0 {
				spec = append(spec, YAMLItem{f, plain})
			}
		}
		item := YAMLMap{{"kind", "mcp"}, {"key", key}, {"name", inst.Name}, {"json_spec", spec}, {"bindings", bindings}}
		if specType == "url" && inst.ContextSigning {
			item = append(item, YAMLItem{"context_secret", ref(key+"_context_secret", "context signing secret")})
		}
		switch {
		case inst.Machine != "":
			item = append(item, YAMLItem{"machine", inst.Machine})
		case inst.RunOn == "machine":
			// A machine a bundle cannot name: an import refuses run_on
			// machine without one until it names one.
			warn("MCP connection '%s' runs on a machine a bundle cannot name (revoked, gone or sharing its name); "+
				"it is exported as run_on: machine without one", inst.Name)
			item = append(item, YAMLItem{"run_on", inst.RunOn})
		case inst.RunOn == "machines":
			item = append(item, YAMLItem{"run_on", inst.RunOn})
		}
		out = append(out, item)
		keys[inst.ID] = key
		keys[inst.Name] = key
	}
	return out, keys, builtin, nil
}

// exportOpenAPIs are the API connections as kind openapi entries. A secret
// header, query parameter or URL variable is never read: it becomes a secret
// setup field the installer fills, as an MCP server's credentials do.
// credentialName is a query parameter name that reads like a credential: its
// value is never exported, whether or not the connection marked it secret.
var credentialName = regexp.MustCompile(`(?i)key|token|secret|sig|auth|password`)

// splitURL is raw without its userinfo, query string and fragment, with
// whether it had userinfo and its query string. The host is not parsed: a
// base URL may hold {variables} there.
func splitURL(raw string) (clean string, userinfo bool, query string) {
	rest := raw
	if i := strings.IndexByte(rest, '#'); i >= 0 {
		rest = rest[:i]
	}
	if i := strings.IndexByte(rest, '?'); i >= 0 {
		rest, query = rest[:i], rest[i+1:]
	}
	scheme := ""
	if i := strings.Index(rest, "://"); i >= 0 {
		scheme, rest = rest[:i+3], rest[i+3:]
	}
	host, path := rest, ""
	if i := strings.IndexByte(rest, '/'); i >= 0 {
		host, path = rest[:i], rest[i:]
	}
	if i := strings.LastIndexByte(host, '@'); i >= 0 {
		host, userinfo = host[i+1:], true
	}
	return scheme + host + path, userinfo, query
}

// exportOpenAPIs writes the API connections. No value that may be a
// credential leaves the workspace: a secret header, a query parameter named
// like a credential and every URL variable become secret setup fields; the
// base URL's userinfo is dropped and its query string moves to query; a spec
// URL with userinfo or a query string gives way to the stored spec.
func exportOpenAPIs(conns []ExportOpenAPI, setup *exportSetup, warn ExportWarn) ([]any, map[string]string, map[string]bool, error) {
	var out []any
	keys := map[string]string{}
	builtin := map[string]bool{}
	for _, conn := range conns {
		if conn.Builtin {
			builtin[conn.ID] = true
			continue
		}
		key := ExportBundleKey("openapi", conn.Name, conn.ID)
		ref := func(field, what string) string {
			k := ExportSetupKey(field)
			setup.add(k, conn.Name+": "+what, "secret", "Provide "+what+" for "+conn.Name+".")
			return "${setup." + k + "}"
		}
		param := func(m *YAMLMap, name, what string, secret bool, value *string) {
			switch {
			case secret || credentialName.MatchString(name):
				m.set(name, ref(key+"_"+name, what+" "+name))
			case value != nil:
				m.set(name, *value)
			}
		}
		baseURL, userinfo, rawQuery := splitURL(conn.BaseURL)
		if userinfo {
			warn("API connection '%s' is exported without the credentials in its base URL; add them as a header after import", conn.Name)
		}
		query := YAMLMap{}
		if rawQuery != "" {
			values, err := url.ParseQuery(rawQuery)
			if err != nil {
				return nil, nil, nil, exportInvalid("API connection '%s' could not be exported: the query string of its base URL is malformed", conn.Name)
			}
			names := make([]string, 0, len(values))
			for name := range values {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				v := values[name][0]
				param(&query, name, "query parameter", false, &v)
			}
		}
		for _, p := range conn.Query {
			param(&query, p.Name, "query parameter", p.Secret, p.Value)
		}
		headers := YAMLMap{}
		for _, p := range conn.Headers {
			param(&headers, p.Name, "header", p.Secret, p.Value)
		}
		item := YAMLMap{{"kind", "openapi"}, {"key", key}, {"name", conn.Name}, {"description", conn.Description}, {"base_url", baseURL}}
		switch {
		case conn.SpecURL != nil:
			specURL, userinfo, rawQuery := splitURL(*conn.SpecURL)
			switch {
			case !userinfo && rawQuery == "":
				item = append(item, YAMLItem{"spec_url", specURL})
			case conn.Spec != nil:
				warn("API connection '%s' is exported with its stored spec: its spec URL carries a query string or credentials", conn.Name)
				item = append(item, YAMLItem{"spec", conn.Spec})
			case userinfo || credentialQuery(rawQuery):
				return nil, nil, nil, exportInvalid("API connection '%s' could not be exported: its spec URL carries credentials and no stored spec can replace it", conn.Name)
			default:
				warn("API connection '%s' is exported with its spec URL without its query string", conn.Name)
				item = append(item, YAMLItem{"spec_url", specURL})
			}
		case conn.Spec != nil:
			item = append(item, YAMLItem{"spec", conn.Spec})
		}
		vars := YAMLMap{}
		for _, v := range conn.Variables {
			vars.set(v, ref(key+"_"+v, "URL variable "+v))
		}
		item = append(item, YAMLItem{"headers", headers}, YAMLItem{"query", query}, YAMLItem{"variables", vars})
		if conn.Auth {
			warn("API connection '%s' is exported without its authentication (OAuth or API key); set it up again after import", conn.Name)
		}
		out = append(out, item)
		keys[conn.ID] = key
	}
	return out, keys, builtin, nil
}

// credentialQuery is a query string with a parameter named like a credential,
// or one that does not parse.
func credentialQuery(raw string) bool {
	values, err := url.ParseQuery(raw)
	if err != nil {
		return true
	}
	for name := range values {
		if credentialName.MatchString(name) {
			return true
		}
	}
	return false
}

func yamlGet(m YAMLMap, key string) (any, bool) {
	for _, it := range m {
		if it.Key == key {
			return it.Value, true
		}
	}
	return nil, false
}

// set is dict assignment: a present key keeps its position.
func (m *YAMLMap) set(key string, v any) {
	for i := range *m {
		if (*m)[i].Key == key {
			(*m)[i].Value = v
			return
		}
	}
	*m = append(*m, YAMLItem{key, v})
}

func exportAgents(agents []ExportAgent, skillKeys, mcpKeys map[string]string, builtinMCP map[string]bool,
	apiKeys map[string]string, builtinAPI map[string]bool, setup *exportSetup) ([]any, map[string]string, error) {
	keys := map[string]string{}
	for _, a := range agents {
		keys[a.ID] = ExportBundleKey("agent", a.Name, a.ID)
	}
	var out []any
	for _, a := range agents {
		key := keys[a.ID]
		setupKey := ExportSetupKey("model_" + key)
		setup.fields = append(setup.fields, YAMLMap{{"key", setupKey}, {"label", "Model for " + a.Name}, {"type", "string"},
			{"required", true}, {"help", "Choose a model available in the destination workspace."}})
		skills := []any{}
		for _, s := range a.Skills {
			k, ok := skillKeys[s.ID]
			if !ok {
				return nil, nil, exportInvalid("Skill '%s' attached to agent '%s' could not be exported", s.Name, a.Name)
			}
			skills = append(skills, k)
		}
		toolsets, connections := []any{}, []any{}
		has := func(list []any, v string) bool {
			for _, x := range list {
				if x == v {
					return true
				}
			}
			return false
		}
		for _, t := range a.Tools {
			if !t.HasName {
				continue
			}
			switch t.Type {
			case "code":
				if has(toolsets, t.Name) {
					continue
				}
				if t.Files == nil {
					toolsets = append(toolsets, t.Name)
					continue
				}
				files := make([]any, len(t.Files))
				for i, f := range t.Files {
					files[i] = YAMLMap{{"path", f.Path}, {"access", f.Access}}
				}
				toolsets = append(toolsets, YAMLMap{{"name", t.Name}, {"files", files}})
			case ToolConnection:
				k, ok := mcpKeys[t.Name]
				if !ok {
					k, ok = apiKeys[t.Name]
				}
				if !ok {
					if builtinMCP[t.Name] || builtinAPI[t.Name] {
						continue
					}
					return nil, nil, exportInvalid("Connection '%s' attached to agent '%s' could not be exported: it is not a connection of this workspace", t.Name, a.Name)
				}
				if !has(connections, k) {
					connections = append(connections, k)
				}
			}
		}
		out = append(out, YAMLMap{{"key", key}, {"name", a.Name}, {"description", ""}, {"instruction", a.Instruction},
			{"model", "${setup." + setupKey + "}"}, {"connections", connections}, {"skills", skills}, {"toolsets", toolsets}})
	}
	return out, keys, nil
}

func exportAutomations(triggers []ExportTrigger, agentKeys map[string]string, warn ExportWarn) []any {
	var out []any
	for _, t := range triggers {
		agentKey, ok := agentKeys[t.AgentID]
		if !ok {
			warn("Skipping trigger '%s' targeting an agent outside the bundle", t.Name)
			continue
		}
		if t.HasConditions {
			warn("Skipping trigger '%s' with conditions not represented in bundles", t.Name)
			continue
		}
		if t.Kind != "cron" {
			warn("Skipping unsupported trigger '%s' of type '%s'", t.Name, t.Kind)
			continue
		}
		prompt, isStr := t.Text.(string)
		if !isStr || strings.TrimFunc(prompt, exportPySpace) == "" {
			warn("Skipping cron trigger '%s' without task text", t.Name)
			continue
		}
		out = append(out, YAMLMap{{"key", ExportBundleKey("automation", t.Name, t.ID)}, {"type", "cron"}, {"cron", t.Cron},
			{"timezone", t.Timezone}, {"agent", agentKey}, {"prompt", prompt}, {"enabled", t.Enabled}})
	}
	return out
}
