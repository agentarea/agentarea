package service

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	catalogapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/catalog/api"
	identityapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/api"
	modelsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/models/api"
)

const (
	githubSkillNotApplied = "changes not applied: a GitHub skill is not re-imported on redeploy"
	orphanedDetail        = "removed from the bundle; left in place, not deleted"
	// A trigger left on would keep starting work nobody deploys any more.
	orphanedTriggerDetail = "removed from the bundle; switched off, not deleted"
	notYetCreated         = "<created by this deploy>"
	placeholderSubjectID  = "00000000-0000-0000-0000-000000000000"
	maxSkillErrorLength   = 300
	maxContextSecretLen   = 512
)

func supportedCommands() []string {
	return []string{"bunx", "deno", "node", "npx", "python", "python3", "uv", "uvx"}
}

func editGuarded() []EntityKind {
	return []EntityKind{KindMCP, KindOpenAPI, KindSkill, KindAgent, KindTask, KindApp, KindStream, KindChannel, KindAutomation}
}

func ownedAction(a InstallAction) bool {
	switch a {
	case ActionCreated, ActionUpdated, ActionUnchanged, ActionOrphaned, ActionSkipped:
		return true
	case ActionReused:
		return false
	}
	return false
}

func linkedAction(a InstallAction) bool {
	switch a {
	case ActionCreated, ActionUpdated, ActionUnchanged, ActionReused:
		return true
	case ActionOrphaned, ActionSkipped:
		return false
	}
	return false
}

// orphanTrigger is a kind whose orphan a deploy switches off: a trigger.
func orphanTrigger(k EntityKind) bool { return k == KindAutomation || k == KindChannel }

func writes(s EntityStatus) bool { return s == StatusWillCreate || s == StatusWillUpdate }

type bundleSpec interface {
	specKey() string
	renamedFrom() *string
	dump() wirejson.Object
}

func (m BundleMCP) specKey() string        { return m.Key }
func (s BundleSkill) specKey() string      { return s.Key }
func (a BundleAgent) specKey() string      { return a.Key }
func (ch BundleChannel) specKey() string   { return ch.Key }
func (a BundleAutomation) specKey() string { return a.Key }
func (p BundlePolicy) specKey() string     { return p.Key }

func (m BundleMCP) renamedFrom() *string        { return m.RenamedFrom }
func (s BundleSkill) renamedFrom() *string      { return s.RenamedFrom }
func (a BundleAgent) renamedFrom() *string      { return a.RenamedFrom }
func (ch BundleChannel) renamedFrom() *string   { return ch.RenamedFrom }
func (a BundleAutomation) renamedFrom() *string { return a.RenamedFrom }
func (p BundlePolicy) renamedFrom() *string     { return p.RenamedFrom }

func specsOf[T bundleSpec](items []T) []bundleSpec {
	out := make([]bundleSpec, len(items))
	for i, x := range items {
		out[i] = x
	}
	return out
}

func bundleEntities(b *Bundle, kind EntityKind) []bundleSpec {
	switch kind {
	case KindMCP:
		return specsOf(b.MCPs)
	case KindSkill:
		return specsOf(b.Skills)
	case KindAgent:
		return specsOf(b.Agents)
	case KindChannel:
		return specsOf(b.Channels)
	case KindAutomation:
		return specsOf(b.Automations)
	case KindPolicy:
		return specsOf(b.Policies)
	case KindStream:
		return specsOf(b.Streams)
	case KindOpenAPI:
		return specsOf(b.OpenAPI)
	case KindTask:
		return specsOf(b.Tasks)
	case KindProject:
		return specsOf(b.Projects)
	case KindApp:
		return specsOf(b.Apps)
	case KindFile:
		return specsOf(b.Data)
	}
	return nil
}

func triggerName(b *Bundle, key string) string { return b.Name + ":" + key }

func resolveTree(v any, values wirejson.Object) any {
	switch x := v.(type) {
	case string:
		return resolvePlaceholders(x, values)
	case wirejson.Object:
		out := make(wirejson.Object, len(x))
		for i, m := range x {
			out[i] = wirejson.Member{Key: m.Key, Value: resolveTree(m.Value, values)}
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = resolveTree(e, values)
		}
		return out
	}
	return v
}

func secretKeys(b *Bundle) map[string]bool {
	out := map[string]bool{}
	for _, f := range b.Setup {
		if f.Type == SetupSecret {
			out[f.Key] = true
		}
	}
	return out
}

// given is a setup value that counts as supplied: not missing, not a blank string.
func given(v any) bool {
	if v == nil {
		return false
	}
	if s, ok := v.(string); ok {
		return pyStrip(s) != ""
	}
	return true
}

func suppliedKeys(supplied wirejson.Object) map[string]bool {
	out := map[string]bool{}
	for _, m := range supplied {
		if given(m.Value) {
			out[m.Key] = true
		}
	}
	return out
}

// effectiveSetup is the setup in force: defaults, then remembered values, then supplied ones.
func effectiveSetup(b *Bundle, supplied wirejson.Object, prior *priorInstall) wirejson.Object {
	values := wirejson.Object{}
	for _, f := range b.Setup {
		if given(f.Default) {
			values.Set(f.Key, f.Default)
		}
	}
	for _, m := range rememberedSetup(b, nil, prior) {
		values.Set(m.Key, m.Value)
	}
	for _, m := range supplied {
		if given(m.Value) {
			values.Set(m.Key, m.Value)
		}
	}
	return values
}

// rememberedSetup is the non-secret values supplied to this and earlier installs.
func rememberedSetup(b *Bundle, supplied wirejson.Object, prior *priorInstall) wirejson.Object {
	secret := secretKeys(b)
	public := map[string]bool{}
	for _, f := range b.Setup {
		if !secret[f.Key] {
			public[f.Key] = true
		}
	}
	merged := wirejson.Object{}
	if prior != nil {
		merged = append(merged, prior.result.SetupValues...)
	}
	for _, m := range supplied {
		merged.Set(m.Key, m.Value)
	}
	out := wirejson.Object{}
	for _, m := range merged {
		if public[m.Key] && given(m.Value) {
			out = append(out, m)
		}
	}
	return out
}

// specFingerprint is sha256 of spec with its non-secret setup placeholders resolved.
func specFingerprint(b *Bundle, spec bundleSpec, values wirejson.Object) (string, error) {
	secret := secretKeys(b)
	public := wirejson.Object{}
	for _, m := range values {
		if !secret[m.Key] {
			public = append(public, m)
		}
	}
	return sha256Dumps(resolveTree(omit(spec.dump(), "renamed_from"), public))
}

// channelCredentials are the channel's bound credentials that resolve fully
// from values; with supplied, only those whose setup keys were all given.
func channelCredentials(ch BundleChannel, values wirejson.Object, supplied map[string]bool) StrPairs {
	out := StrPairs{}
	for _, b := range ch.Bindings {
		refs := setupRefsOf(b.Value)
		if supplied != nil {
			all := len(refs) > 0
			for _, k := range refs {
				all = all && supplied[k]
			}
			if !all {
				continue
			}
		}
		v := resolvePlaceholders(b.Value, values)
		if len(setupRefsOf(v)) == 0 {
			out = append(out, StrPair{Key: b.Key, Value: v})
		}
	}
	return out
}

func refsIn(v any, into map[string]bool) {
	switch x := v.(type) {
	case string:
		for _, k := range setupRefsOf(x) {
			into[k] = true
		}
	case wirejson.Object:
		for _, m := range x {
			refsIn(m.Value, into)
		}
	case []any:
		for _, e := range x {
			refsIn(e, into)
		}
	}
}

func secretReferenceIssue(channelKey string, keys []string) PreviewIssue {
	return blockIssue(channelKey, fmt.Sprintf("channel '%s': %s name a workspace secret, which a deploy never replaces "+
		"with a value; change that secret, or leave the setup value out", channelKey, strings.Join(keys, ", ")))
}

func linkedID(r *InstallResult, kind EntityKind, key string) *string {
	for _, e := range r.Entities {
		if e.Kind == kind && e.Key == key && linkedAction(e.Action) {
			return e.ID
		}
	}
	return nil
}

func hasID(e InstalledEntity) bool { return e.ID != nil && *e.ID != "" }

// priorInstall is what the last install of a bundle declared and left behind.
type priorInstall struct {
	bundle Bundle
	result InstallResult
}

func (p *priorInstall) owned(kind EntityKind, key string) *InstalledEntity {
	for i, e := range p.result.Entities {
		if e.Kind == kind && e.Key == key && hasID(e) && ownedAction(e.Action) {
			return &p.result.Entities[i]
		}
	}
	return nil
}

func (p *priorInstall) spec(kind EntityKind, key string) bundleSpec {
	for _, s := range bundleEntities(&p.bundle, kind) {
		if s.specKey() == key {
			return s
		}
	}
	return nil
}

func (p *priorInstall) reused(kind EntityKind, key string) *InstalledEntity {
	for i, e := range p.result.Entities {
		if e.Kind == kind && e.Key == key && hasID(e) && e.Action == ActionReused {
			return &p.result.Entities[i]
		}
	}
	return nil
}

func (p *priorInstall) recorded(kind EntityKind, key string) *string {
	for _, e := range p.result.Entities {
		if e.Kind == kind && e.Key == key && hasID(e) {
			return e.ID
		}
	}
	return nil
}

func (p *priorInstall) ownedEntities() []InstalledEntity {
	var out []InstalledEntity
	for _, e := range p.result.Entities {
		if hasID(e) && ownedAction(e.Action) {
			out = append(out, e)
		}
	}
	return out
}

// fingerprint is what was last applied to key; a record predating fingerprints derives it.
func (p *priorInstall) fingerprint(kind EntityKind, key string) (*string, error) {
	ref := p.owned(kind, key)
	if ref == nil {
		return nil, nil
	}
	if ref.Fingerprint != nil {
		return ref.Fingerprint, nil
	}
	spec := p.spec(kind, key)
	if spec == nil {
		return nil, nil
	}
	fp, err := specFingerprint(&p.bundle, spec, p.values())
	if err != nil {
		return nil, err
	}
	return &fp, nil
}

// values are the setup values the last install was written with, secrets left out.
func (p *priorInstall) values() wirejson.Object {
	values := wirejson.Object{}
	for _, f := range p.bundle.Setup {
		if given(f.Default) {
			values.Set(f.Key, f.Default)
		}
	}
	for _, m := range p.result.SetupValues {
		values.Set(m.Key, m.Value)
	}
	return values
}

type entityRef struct {
	kind EntityKind
	key  string
}

func sameID(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func (p *priorInstall) depsChanged(deps []entityRef, current func(entityRef) *string) bool {
	for _, d := range deps {
		if !sameID(current(d), linkedID(&p.result, d.kind, d.key)) {
			return true
		}
	}
	return false
}

// catalogMCP is the catalog server a bundle MCP's catalog id names.
type catalogMCP struct {
	SpecID    string
	Transport *string
}

// bundleExistence answers which entities a deploy finds in the workspace.
type bundleExistence interface {
	refExists(ctx context.Context, kind EntityKind, id string) (bool, error)
	findTrigger(ctx context.Context, name, agentID string, recorded *string) (*string, error)
	findPolicy(ctx context.Context, p BundlePolicy, agentID *string) (*string, error)
	// channelCredentialKeys are the channel's stored credential keys, each true
	// when it names a workspace secret; nil when nothing can be read.
	channelCredentialKeys(ctx context.Context, id string) (map[string]bool, error)
	// streamNamed is the workspace's stream called name, nil when there is none.
	streamNamed(ctx context.Context, name string) (*string, error)
	// taskNamed are the workspace's saved tasks called name.
	taskNamed(ctx context.Context, name string) ([]catalogapi.BundleTaskRef, error)
	// tasksWithStep are the workspace's saved tasks that have task id as a step.
	tasksWithStep(ctx context.Context, id string) ([]catalogapi.BundleTaskHolder, error)
}

// deployChecks are the questions only the workspace answers, asked of every write.
type deployChecks interface {
	catalogMCP(ctx context.Context, catalogID string) (*catalogMCP, error)
	agentProblem(ctx context.Context, a BundleAgent, modelID string, toolsets []catalogapi.BundleTool, clientID *string) (string, error)
	automationProblem(ctx context.Context, b *Bundle, a BundleAutomation, values wirejson.Object, creates bool) (string, error)
	mayEdit(ctx context.Context, kind EntityKind, id string) (bool, error)
	// secretsDiffer reports a supplied secret the MCP instance does not store already.
	secretsDiffer(ctx context.Context, instanceID string, values map[string]string, contextSecret *string) (bool, error)
	// specEditRefusal is why the caller may not edit the spec an MCP instance runs from, "" when they may.
	specEditRefusal(ctx context.Context, instanceID string) (string, error)
	secretProblem(ctx context.Context, name string) (string, error)
	// machine is the workspace's one machine called name the caller may run
	// an MCP server on; problem when there is none, several, or it may not.
	machine(ctx context.Context, name string) (id, problem string, err error)
	// anyMachine is "" when the caller may run an MCP server on any of the
	// workspace's machines; else the problem.
	anyMachine(ctx context.Context) (problem string, err error)
	// existing is the one connection of kind the workspace has under name; problem when it has none or several.
	existing(ctx context.Context, kind EntityKind, name string) (id, problem string, err error)
	// modelID is the model instance of one of kinds ref names: its id, or the
	// name of one; problem, about setting, when it names none or several.
	modelID(ctx context.Context, setting string, kinds []string, ref string) (id, problem string, err error)
	billingCurrency() string
	streamProblem(ctx context.Context, spec catalogapi.BundleStreamSpec) (string, error)
	openAPIProblem(ctx context.Context, spec catalogapi.BundleOpenAPISpec) (string, error)
	// appProblem is why publishing the app would be refused, "" when it would
	// not, and the names it reads whose connection is not ready to use.
	appProblem(ctx context.Context, spec catalogapi.BundleAppSpec) (problem string, notReady []string, err error)
	// fileProblem is why the workspace refuses a file at path, "" when it does not.
	fileProblem(path string) string
	// isAdmin is the policy API's admin check of the caller.
	isAdmin(ctx context.Context) (bool, error)
	// ceilingProblem is why the rule loosens a ceiling of the workspace, "" when it does not.
	ceilingProblem(ctx context.Context, r catalogapi.BundleRule) (string, error)
	// members are the members of the workspace the deploy writes into.
	members(ctx context.Context) ([]identityapi.Member, error)
}

// bundleShapes are the owners' pure checks a plan applies.
type bundleShapes interface {
	SkillProblem(content string) string
	SkillDescription(content string) string
	SkillMainFile(paths []string) (string, bool)
	CarriesSecretRef(v any) bool
	RuleProblem(r catalogapi.BundleRule) string
	ContextSecretLength() (minimum, maximum int)
	HeaderIsSecret(name string) bool
}

type noExistence struct{}

func (noExistence) refExists(context.Context, EntityKind, string) (bool, error) { return false, nil }
func (noExistence) findTrigger(context.Context, string, string, *string) (*string, error) {
	return nil, nil
}
func (noExistence) findPolicy(context.Context, BundlePolicy, *string) (*string, error) {
	return nil, nil
}
func (noExistence) channelCredentialKeys(context.Context, string) (map[string]bool, error) {
	return nil, nil
}
func (noExistence) streamNamed(context.Context, string) (*string, error) { return nil, nil }
func (noExistence) tasksWithStep(context.Context, string) ([]catalogapi.BundleTaskHolder, error) {
	return nil, nil
}
func (noExistence) taskNamed(context.Context, string) ([]catalogapi.BundleTaskRef, error) {
	return nil, nil
}

// policyAsRule is p as the governance rule on subjectID: the agent, or the
// workspace of a workspace policy.
func policyAsRule(p BundlePolicy, subjectID string) catalogapi.BundleRule {
	subjectType := "agent"
	if p.Subject == WorkspaceSubject {
		subjectType = "workspace"
	}
	return catalogapi.BundleRule{Enabled: p.Enabled, Priority: p.Priority, SubjectType: subjectType, SubjectID: subjectID,
		Target: p.Target, Effect: p.Effect, Params: nonNilObject(p.Params), Condition: p.Condition}
}

// plainJSON is v with every object as map[string]any.
func plainJSON(v any) any {
	switch x := v.(type) {
	case wirejson.Object:
		out := make(map[string]any, len(x))
		for _, m := range x {
			out[m.Key] = plainJSON(m.Value)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = plainJSON(e)
		}
		return out
	}
	return v
}

func specString(spec *wirejson.Object, key string) (string, bool) {
	if spec == nil {
		return "", false
	}
	v, _ := spec.Get(key)
	s, ok := v.(string)
	return s, ok
}

// mcpUnsupported is why the MCP cannot run in the container runtime, "" when it can.
func mcpUnsupported(m BundleMCP) string {
	if m.Catalog != nil {
		return ""
	}
	if t, _ := specString(m.JSONSpec, "type"); t != "command" {
		return ""
	}
	command, _ := specString(m.JSONSpec, "command")
	command = pyStrip(command)
	runtimes := strings.Join(supportedCommands(), ", ")
	switch {
	case command == "":
		return "command MCP has no 'command'"
	case strings.Contains(command, "${CLAUDE_PLUGIN_ROOT}") || strings.Contains(command, "$CLAUDE_PLUGIN_ROOT"):
		return "command references a plugin-local binary (${CLAUDE_PLUGIN_ROOT}); not available in the container runtime"
	case strings.HasPrefix(command, "/") || strings.HasPrefix(command, "./") || strings.HasPrefix(command, "../"):
		return fmt.Sprintf("command '%s' is a local path; only published runtimes (%s) are supported", command, runtimes)
	}
	for _, c := range supportedCommands() {
		if c == command {
			return ""
		}
	}
	return fmt.Sprintf("command '%s' is not a supported runtime (%s)", command, runtimes)
}

func secretDestination(m BundleMCP) string {
	raw, ok := specString(m.JSONSpec, "endpoint_url")
	if !ok || raw == "" {
		raw, ok = specString(m.JSONSpec, "url")
	}
	if ok && raw != "" {
		if u, err := url.Parse(raw); err == nil && u.Hostname() != "" {
			return strings.ToLower(u.Hostname())
		}
	}
	if m.Catalog != nil && *m.Catalog != "" {
		return fmt.Sprintf("catalog server '%s'", *m.Catalog)
	}
	return "a local server"
}

func jsonSpecSetupRefs(spec *wirejson.Object) []string {
	if spec == nil || len(*spec) == 0 {
		return nil
	}
	var out []string
	for _, k := range []string{"endpoint_url", "url"} {
		if s, ok := specString(spec, k); ok {
			out = append(out, setupRefsOf(s)...)
		}
	}
	if args, ok := spec.Get("args"); ok {
		if l, ok := args.([]any); ok {
			for _, a := range l {
				if s, ok := a.(string); ok {
					out = append(out, setupRefsOf(s)...)
				}
			}
		}
	}
	return out
}

func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n-3]) + "..."
}

func skillContentError(shapes bundleShapes, content string) string {
	problem := shapes.SkillProblem(content)
	if problem == "" {
		return ""
	}
	problem = strings.Join(strings.Fields(strings.TrimPrefix(problem, "Failed to parse skill content: ")), " ")
	return truncateRunes(problem, maxSkillErrorLength) + " (check the frontmatter between the '---' lines)"
}

// skillProblem is why the skill's SKILL.md is refused, "" when it is not, and then whether it lacks the
// description. A skill the bundle only links to is not read here.
func skillProblem(shapes bundleShapes, s BundleSkill) (problem string, undescribed bool) {
	check := func(content string) (string, bool) {
		if p := skillContentError(shapes, content); p != "" {
			return p, false
		}
		return "", shapes.SkillDescription(content) == ""
	}
	switch s.SourceType {
	case "content":
		if s.Content == nil {
			return check("")
		}
		return check(*s.Content)
	case "files":
		var files StrPairs
		if s.Files != nil {
			files = *s.Files
		}
		paths := make([]string, len(files))
		for i, f := range files {
			paths[i] = f.Key
		}
		main, ok := shapes.SkillMainFile(paths)
		if !ok || strings.Contains(main, "/") {
			return "files must include a SKILL.md at the root", false
		}
		content, _ := files.Get(main)
		return check(content)
	}
	return "", false
}

// requiredSetupErrors blocks required setup fields without a value; needed
// narrows them to the keys a redeploy writes.
func requiredSetupErrors(b *Bundle, values wirejson.Object, needed map[string]bool) []PreviewIssue {
	var out []PreviewIssue
	for _, f := range b.Setup {
		if !f.Required || (needed != nil && !needed[f.Key]) {
			continue
		}
		v, ok := values.Get(f.Key)
		if !ok {
			v = f.Default
		}
		if !given(v) {
			out = append(out, blockIssue(f.Key, fmt.Sprintf("required setup field '%s' is missing", f.Key)))
		}
	}
	return out
}

// contextSecretErrors blocks a context_secret value the MCP service would refuse.
func contextSecretErrors(shapes bundleShapes, b *Bundle, values wirejson.Object) []PreviewIssue {
	minimum, _ := shapes.ContextSecretLength()
	var out []PreviewIssue
	for _, m := range b.MCPs {
		for _, key := range setupRefs(m.ContextSecret) {
			v, _ := values.Get(key)
			if v == nil || pyStr(v) == "" {
				continue
			}
			if n := utf8.RuneCountInString(pyStr(v)); n < minimum || n > maxContextSecretLen {
				out = append(out, blockIssue(key, fmt.Sprintf("setup field '%s' is the context_secret of mcp '%s' and must be %d to %d characters long",
					key, m.Key, minimum, maxContextSecretLen)))
			}
		}
	}
	return out
}

// bundleAnalyzer builds the import preview of a bundle.
type bundleAnalyzer struct {
	existence bundleExistence
	prior     *priorInstall
	checks    deployChecks
	shapes    bundleShapes
	supplied  wirejson.Object
	// revision is the install the plan updates, as last written; nil on a first install.
	revision *installRevision
	// others are the workspace's other installs, whose entities this bundle may not take.
	others []otherInstall

	planned    map[entityRef]EntityStatus
	ids        map[entityRef]string
	unfinished map[string]bool
	pkg        *Bundle
	values     wirejson.Object
	// neededSetup are the setup keys this deploy writes; nil on a first install.
	neededSetup map[string]bool
	// approverNames and approverRefs are each approval policy's approvers, as shown and as written into its rule.
	approverNames, approverRefs map[string][]string
}

func (a *bundleAnalyzer) analyze(ctx context.Context, b *Bundle) (ImportPreview, error) {
	if a.existence == nil {
		a.existence = noExistence{}
	}
	var issues []PreviewIssue
	var entities []PreviewEntity
	a.planned, a.ids, a.unfinished = map[entityRef]EntityStatus{}, map[entityRef]string{}, map[string]bool{}
	a.approverNames, a.approverRefs = map[string][]string{}, map[string][]string{}
	a.pkg = b
	renames, renameIssues := renamesOf(b, a.prior)
	issues = append(issues, renameIssues...)
	a.prior = a.prior.renamed(renames)
	a.values = effectiveSetup(b, a.supplied, a.prior)

	setupKeys, skillKeys, agentKeys := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, f := range b.Setup {
		setupKeys[f.Key] = true
	}
	for _, s := range b.Skills {
		skillKeys[s.Key] = true
	}
	for _, ag := range b.Agents {
		agentKeys[ag.Key] = true
	}

	a.checkDuplicateKeys(b, &issues)
	unsupported, err := a.analyzeMCPs(ctx, b, setupKeys, &entities, &issues)
	if err != nil {
		return ImportPreview{}, err
	}
	steps := []func() error{
		func() error { return a.analyzeOpenAPIs(ctx, b, setupKeys, &entities, &issues) },
		func() error { return a.checkContextSecrets(ctx, b, &issues) },
		func() error { return a.checkMachines(ctx, b, &issues) },
		func() error { return a.analyzeSkills(ctx, b, &entities, &issues) },
		func() error {
			a.analyzeAgents(b, skillKeys, setupKeys, agentKeys, unsupported, &issues)
			return nil
		},
		func() error { return a.populateAgentEntities(ctx, b, &entities) },
		func() error { return a.analyzeTasks(ctx, b, agentKeys, &entities, &issues) },
		func() error { a.agentsWithMovedTasks(b, entities); a.movedTaskProblems(b, &issues); return nil },
		func() error { return a.analyzeApps(ctx, b, &entities, &issues) },
		func() error { return a.analyzeFiles(ctx, b, &entities, &issues) },
		func() error {
			return a.analyzeProjects(ctx, b, map[EntityKind]map[string]bool{KindAgent: agentKeys, KindSkill: skillKeys}, &entities, &issues)
		},
		func() error { return a.analyzeStreams(ctx, b, setupKeys, &entities, &issues) },
		func() error { return a.analyzeChannels(ctx, b, agentKeys, setupKeys, &entities, &issues) },
		func() error { return a.analyzeAutomations(ctx, b, agentKeys, setupKeys, &entities, &issues) },
		func() error { return a.analyzePolicies(ctx, b, agentKeys, &entities, &issues) },
		func() error { a.checkTriggerNames(b, &issues); return nil },
		func() error { return a.reportOrphans(ctx, b, &entities, &issues) },
		func() error { return a.checkOwnership(ctx, entities, &issues) },
		func() error {
			if a.checks == nil {
				return nil
			}
			return a.checkWrites(ctx, b, &issues)
		},
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return ImportPreview{}, err
		}
	}

	for i, e := range entities {
		if from, ok := renames[entityRef{e.Kind, e.Key}]; ok {
			d := fmt.Sprintf("renamed %s → %s", from, e.Key)
			if e.Detail != nil {
				d += "; " + *e.Detail
			}
			entities[i].Detail = &d
		}
	}
	a.attachApprovals(b, entities)
	a.neededSetup = a.needed(b)
	setup := append([]SetupField{}, b.Setup...)
	if a.neededSetup != nil {
		for i, f := range setup {
			_, has := a.values.Get(f.Key)
			setup[i].Required = f.Required && a.neededSetup[f.Key] && !has
		}
	}
	digest, err := a.digest(b, entities)
	if err != nil {
		return ImportPreview{}, err
	}
	return ImportPreview{Bundle: *b, Setup: setup, Entities: entities, Issues: issues,
		Installable: len(blocks(issues)) == 0, PlanDigest: &digest}, nil
}

// digest names the plan: the bundle and what it does with each entity, to
// which id, with which resolved spec.
func (a *bundleAnalyzer) digest(b *Bundle, entities []PreviewEntity) (string, error) {
	specs := map[entityRef]bundleSpec{}
	for _, kind := range entityKinds() {
		for _, s := range bundleEntities(b, kind) {
			specs[entityRef{kind, s.specKey()}] = s
		}
	}
	type row struct {
		values []any
		repr   string
	}
	rows := make([]row, 0, len(entities))
	for _, e := range entities {
		ref := entityRef{e.Kind, e.Key}
		var id, fp any
		if v, ok := a.ids[ref]; ok {
			id = v
		}
		if spec, ok := specs[ref]; ok {
			f, err := specFingerprint(b, spec, a.values)
			if err != nil {
				return "", err
			}
			fp = f
		}
		values := []any{string(e.Kind), e.Key, string(e.Status), id, fp}
		rows = append(rows, row{values, pyRepr(values)})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].repr < rows[j].repr })
	plan := make([]any, len(rows))
	for i, r := range rows {
		plan[i] = r.values
	}
	named := wirejson.Object{{Key: "bundle", Value: b.Dump()}, {Key: "plan", Value: plan}}
	if a.revision != nil {
		named.Set("install", []any{a.revision.id, a.revision.updatedAt})
	}
	if len(a.approverRefs) > 0 {
		keys := make([]string, 0, len(a.approverRefs))
		for k := range a.approverRefs {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		resolved := wirejson.Object{}
		for _, k := range keys {
			resolved.Set(k, strList(a.approverRefs[k]))
		}
		named.Set("approvers", resolved)
	}
	return sha256Dumps(named)
}

func (a *bundleAnalyzer) priorSpec(kind EntityKind, key string) bundleSpec {
	if a.prior == nil || a.prior.owned(kind, key) == nil {
		return nil
	}
	return a.prior.spec(kind, key)
}

func (a *bundleAnalyzer) needed(b *Bundle) map[string]bool {
	if a.prior == nil {
		return nil
	}
	out := map[string]bool{}
	for _, kind := range entityKinds() {
		for _, item := range bundleEntities(b, kind) {
			status := a.planned[entityRef{kind, item.specKey()}]
			switch {
			case status == StatusWillCreate:
				refsIn(item.dump(), out)
			case status == StatusWillUpdate && kind == KindAgent:
				ag := item.(BundleAgent)
				for _, k := range append(setupRefs(ag.Model), setupRefs(ag.Client)...) {
					out[k] = true
				}
			case kind == KindChannel && a.unfinished[item.specKey()]:
				refsIn(item.(BundleChannel).Bindings.object(), out)
			}
		}
	}
	return out
}

func (a *bundleAnalyzer) current(ref entityRef) *string {
	if v, ok := a.ids[ref]; ok {
		return &v
	}
	return nil
}

// plan is one entity's status against the previous install of the bundle.
func (a *bundleAnalyzer) plan(ctx context.Context, kind EntityKind, spec bundleSpec, deps []entityRef,
	findExisting func() (*string, error)) (EntityStatus, error) {
	ref := entityRef{kind, spec.specKey()}
	var owned *InstalledEntity
	if a.prior != nil {
		owned = a.prior.owned(kind, ref.key)
	}
	exists := false
	if owned != nil {
		var err error
		if exists, err = a.existence.refExists(ctx, kind, *owned.ID); err != nil {
			return "", err
		}
	}
	var status EntityStatus
	if exists {
		a.ids[ref] = *owned.ID
		fp, err := specFingerprint(a.pkg, spec, a.values)
		if err != nil {
			return "", err
		}
		last, err := a.prior.fingerprint(kind, ref.key)
		if err != nil {
			return "", err
		}
		if last == nil || *last != fp || a.prior.depsChanged(deps, a.current) {
			status = StatusWillUpdate
		} else {
			status = StatusUnchanged
		}
	} else {
		if findExisting == nil {
			findExisting = func() (*string, error) { return a.reusedID(ctx, kind, ref.key) }
		}
		found, err := findExisting()
		if err != nil {
			return "", err
		}
		if found != nil {
			status = StatusAlreadyExists
			a.ids[ref] = *found
		} else {
			status = StatusWillCreate
			a.ids[ref] = notYetCreated
		}
	}
	a.planned[ref] = status
	return status, nil
}

func (a *bundleAnalyzer) reusedID(ctx context.Context, kind EntityKind, key string) (*string, error) {
	if a.prior == nil {
		return nil, nil
	}
	ref := a.prior.reused(kind, key)
	if ref == nil {
		return nil, nil
	}
	ok, err := a.existence.refExists(ctx, kind, *ref.ID)
	if err != nil || !ok {
		return nil, err
	}
	return ref.ID, nil
}

// plannedID is the id key resolves to, nil when this deploy creates it.
func (a *bundleAnalyzer) plannedID(kind EntityKind, key string) *string {
	id, ok := a.ids[entityRef{kind, key}]
	if !ok || id == notYetCreated {
		return nil
	}
	return &id
}

func (a *bundleAnalyzer) findTrigger(ctx context.Context, kind EntityKind, key, agentKey string) (*string, error) {
	agentID := a.plannedID(KindAgent, agentKey)
	if agentID == nil {
		return nil, nil
	}
	var recorded *string
	if a.prior != nil {
		recorded = a.prior.recorded(kind, key)
	}
	return a.existence.findTrigger(ctx, triggerName(a.pkg, key), *agentID, recorded)
}

func (a *bundleAnalyzer) checkWrites(ctx context.Context, b *Bundle, issues *[]PreviewIssue) error {
	for _, ag := range b.Agents {
		if !writes(a.planned[entityRef{KindAgent, ag.Key}]) {
			continue
		}
		model := ""
		if ag.Model != nil {
			model = *ag.Model
		}
		modelID := resolvePlaceholders(model, a.values)
		var client *string
		if ag.Client != nil && *ag.Client != "" {
			client = strp(resolvePlaceholders(*ag.Client, a.values))
		}
		clientText := ""
		if client != nil {
			clientText = *client
		}
		unresolved := false
		settings := []struct{ setting, value string }{{"model", modelID}, {"client", clientText}}
		for _, ts := range ag.Toolsets {
			for _, m := range []struct {
				setting string
				ref     *string
			}{{"image_model", ts.ImageModel}, {"video_model", ts.VideoModel}} {
				if m.ref != nil {
					settings = append(settings, struct{ setting, value string }{
						fmt.Sprintf("toolset '%s' %s", ts.Name, m.setting), resolvePlaceholders(*m.ref, a.values)})
				}
			}
			for _, m := range ts.Models {
				settings = append(settings, struct{ setting, value string }{
					fmt.Sprintf("toolset '%s' models", ts.Name), resolvePlaceholders(m.Name, a.values)})
				if m.ReasoningEffort != nil {
					settings = append(settings, struct{ setting, value string }{
						fmt.Sprintf("toolset '%s' model '%s' reasoning_effort", ts.Name, m.Name), resolvePlaceholders(*m.ReasoningEffort, a.values)})
				}
			}
		}
		for _, s := range settings {
			var optional []string
			for _, key := range setupRefsOf(s.value) {
				if f, ok := b.SetupField(key); ok && !f.Required {
					optional = append(optional, key)
				}
			}
			if len(optional) > 0 {
				*issues = append(*issues, blockIssue(ag.Key, fmt.Sprintf("agent '%s': %s needs setup field(s) %s, which have no value",
					ag.Key, s.setting, strings.Join(optional, ", "))))
			}
			unresolved = unresolved || len(setupRefsOf(s.value)) > 0
		}
		if modelID == "" || unresolved {
			continue
		}
		resolved, problem, err := a.checks.modelID(ctx, "model", []string{modelsapi.KindChat}, modelID)
		if err != nil {
			return err
		}
		if problem != "" {
			*issues = append(*issues, blockIssue(ag.Key, fmt.Sprintf("agent '%s': %s", ag.Key, problem)))
			continue
		}
		toolsets, problem, err := codeTools(ctx, a.checks, ag, a.values)
		if err != nil {
			return err
		}
		if problem != "" {
			*issues = append(*issues, blockIssue(ag.Key, fmt.Sprintf("agent '%s': %s", ag.Key, problem)))
			continue
		}
		problem, err = a.checks.agentProblem(ctx, ag, resolved, toolsets, client)
		if err != nil {
			return err
		}
		if problem != "" {
			*issues = append(*issues, blockIssue(ag.Key, fmt.Sprintf("agent '%s': %s", ag.Key, problem)))
		}
	}
	for _, o := range b.OpenAPI {
		if !writes(a.planned[entityRef{KindOpenAPI, o.Key}]) {
			continue
		}
		problem, err := a.checks.openAPIProblem(ctx, openAPISpecOf(b, o, a.values, true))
		if err != nil {
			return err
		}
		if problem != "" {
			*issues = append(*issues, blockIssue(o.Key, fmt.Sprintf("openapi '%s': %s", o.Key, problem)))
		}
	}
	for _, st := range b.Streams {
		if !writes(a.planned[entityRef{KindStream, st.Key}]) {
			continue
		}
		problem, err := a.checks.streamProblem(ctx, streamSpecOf(st, a.values, func(string) string { return placeholderSubjectID }))
		if err != nil {
			return err
		}
		if problem != "" {
			*issues = append(*issues, blockIssue(st.Key, fmt.Sprintf("stream '%s': %s", st.Key, problem)))
		}
	}
	for _, auto := range b.Automations {
		status := a.planned[entityRef{KindAutomation, auto.Key}]
		if !writes(status) {
			continue
		}
		problem, err := a.checks.automationProblem(ctx, b, auto, a.values, status == StatusWillCreate)
		if err != nil {
			return err
		}
		if problem != "" {
			*issues = append(*issues, blockIssue(auto.Key, fmt.Sprintf("automation '%s': %s", auto.Key, problem)))
		}
	}
	for _, kind := range editGuarded() {
		for _, item := range bundleEntities(b, kind) {
			ref := entityRef{kind, item.specKey()}
			if a.planned[ref] != StatusWillUpdate {
				continue
			}
			id, ok := a.ids[ref]
			allowed := false
			if ok {
				var err error
				if allowed, err = a.checks.mayEdit(ctx, kind, id); err != nil {
					return err
				}
			} else {
				id = "None"
			}
			if !allowed {
				*issues = append(*issues, blockIssue(ref.key, fmt.Sprintf("%s '%s' would be updated, but you may not edit %s %s",
					kind, ref.key, kind, id)))
				continue
			}
			if m, ok := item.(BundleMCP); ok && m.Catalog == nil {
				refusal, err := a.checks.specEditRefusal(ctx, id)
				if err != nil {
					return err
				}
				if refusal != "" {
					*issues = append(*issues, blockIssue(ref.key, fmt.Sprintf("mcp '%s' would be updated, but %s", ref.key, refusal)))
				}
			}
		}
	}
	return nil
}

func (a *bundleAnalyzer) reportOrphans(ctx context.Context, b *Bundle, entities *[]PreviewEntity, issues *[]PreviewIssue) error {
	if a.prior == nil {
		return nil
	}
	for _, ref := range a.prior.ownedEntities() {
		present := false
		for _, s := range bundleEntities(b, ref.Kind) {
			present = present || s.specKey() == ref.Key
		}
		if present {
			continue
		}
		ok, err := a.existence.refExists(ctx, ref.Kind, *ref.ID)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		a.ids[entityRef{ref.Kind, ref.Key}] = *ref.ID
		detail, what := orphanedDetail, "it stays in the workspace as an orphan, not deleted"
		if orphanTrigger(ref.Kind) {
			detail, what = orphanedTriggerDetail, "it is switched off and stays in the workspace as an orphan, not deleted"
		}
		*entities = append(*entities, PreviewEntity{Kind: ref.Kind, Key: ref.Key, Name: ref.Name, Status: StatusOrphaned,
			Detail: strp(detail)})
		*issues = append(*issues, warnIssue(ref.Key, fmt.Sprintf("%s '%s' left the bundle; %s", ref.Kind, ref.Key, what)))
	}
	return nil
}

func (a *bundleAnalyzer) checkDuplicateKeys(b *Bundle, issues *[]PreviewIssue) {
	setupKeys := make([]string, len(b.Setup))
	for i, f := range b.Setup {
		setupKeys[i] = f.Key
	}
	keysOf := func(kind EntityKind) []string {
		var out []string
		for _, s := range bundleEntities(b, kind) {
			out = append(out, s.specKey())
		}
		return out
	}
	for _, group := range []struct {
		label string
		keys  []string
	}{{"setup", setupKeys}, {"connection", append(keysOf(KindMCP), keysOf(KindOpenAPI)...)}, {"skill", keysOf(KindSkill)}, {"agent", keysOf(KindAgent)},
		{"channel", keysOf(KindChannel)}, {"automation", keysOf(KindAutomation)}, {"policy", keysOf(KindPolicy)}, {"stream", keysOf(KindStream)},
		{"task", keysOf(KindTask)}, {"project", keysOf(KindProject)}, {"app", keysOf(KindApp)}, {"file", keysOf(KindFile)}} {
		seen := map[string]bool{}
		for _, k := range group.keys {
			if seen[k] {
				*issues = append(*issues, blockIssue(k, fmt.Sprintf("duplicate %s key '%s'", group.label, k)))
			}
			seen[k] = true
		}
	}
}

func (a *bundleAnalyzer) checkTriggerNames(b *Bundle, issues *[]PreviewIssue) {
	for _, group := range []struct {
		label string
		kind  EntityKind
	}{{"channel", KindChannel}, {"automation", KindAutomation}} {
		for _, item := range bundleEntities(b, group.kind) {
			name := triggerName(b, item.specKey())
			if utf8.RuneCountInString(name) > BundleMaxNameLength {
				*issues = append(*issues, blockIssue(item.specKey(), fmt.Sprintf("%s '%s' would create trigger '%s...' whose name is longer than %d characters",
					group.label, item.specKey(), string([]rune(name)[:40]), BundleMaxNameLength)))
			}
		}
	}
}

// mcpTransport is the MCP's transport type: its json_spec's, else the catalog's.
func (a *bundleAnalyzer) mcpTransport(ctx context.Context, m BundleMCP) (any, error) {
	if m.JSONSpec != nil {
		v, _ := m.JSONSpec.Get("type")
		return v, nil
	}
	if a.checks == nil || m.Catalog == nil {
		return nil, nil
	}
	found, err := a.checks.catalogMCP(ctx, *m.Catalog)
	if err != nil || found == nil || found.Transport == nil {
		return nil, err
	}
	return *found.Transport, nil
}

func (a *bundleAnalyzer) checkContextSecrets(ctx context.Context, b *Bundle, issues *[]PreviewIssue) error {
	for _, m := range b.MCPs {
		if m.ContextSecret == nil {
			continue
		}
		transport, err := a.mcpTransport(ctx, m)
		if err != nil {
			return err
		}
		if transport != nil && transport != "url" {
			*issues = append(*issues, blockIssue(m.Key, fmt.Sprintf("mcp '%s' context_secret applies to url MCPs only", m.Key)))
		}
		for _, key := range setupRefs(m.ContextSecret) {
			f, ok := b.SetupField(key)
			switch {
			case !ok:
				*issues = append(*issues, blockIssue(m.Key, fmt.Sprintf("mcp '%s' context_secret references unknown setup field '%s'", m.Key, key)))
			case f.Type != SetupSecret:
				*issues = append(*issues, blockIssue(m.Key, fmt.Sprintf("mcp '%s' context_secret must come from a setup field of type 'secret'; '%s' is '%s'",
					m.Key, key, f.Type)))
			}
		}
	}
	return nil
}

// checkMachines blocks a placement the MCP service would refuse: a machine
// or any machine for a server that runs no workload of its own, a machine
// the workspace has not exactly one of, or one the caller may not use.
func (a *bundleAnalyzer) checkMachines(ctx context.Context, b *Bundle, issues *[]PreviewIssue) error {
	for _, m := range b.MCPs {
		if m.Machine == nil && (m.RunOn == nil || *m.RunOn == "platform") {
			continue
		}
		field := "machine"
		if m.RunOn != nil {
			field = "run_on"
		}
		transport, err := a.mcpTransport(ctx, m)
		if err != nil {
			return err
		}
		if transport != nil && transport != "docker" && transport != "command" {
			*issues = append(*issues, blockIssue(m.Key, fmt.Sprintf("mcp '%s' %s applies to docker and command MCPs only", m.Key, field)))
			continue
		}
		if a.checks == nil {
			continue
		}
		var problem string
		if m.RunOn != nil {
			problem, err = a.checks.anyMachine(ctx)
		} else {
			_, problem, err = a.checks.machine(ctx, *m.Machine)
		}
		if err != nil {
			return err
		}
		if problem != "" {
			*issues = append(*issues, blockIssue(m.Key, fmt.Sprintf("mcp '%s' %s", m.Key, problem)))
		}
	}
	return nil
}

func (a *bundleAnalyzer) analyzeMCPs(ctx context.Context, b *Bundle, setupKeys map[string]bool, entities *[]PreviewEntity,
	issues *[]PreviewIssue) (map[string]bool, error) {
	unsupported := map[string]bool{}
	for _, m := range b.MCPs {
		if m.Existing {
			if err := a.analyzeExisting(ctx, KindMCP, m.Key, m.Name, entities, issues); err != nil {
				return nil, err
			}
			continue
		}
		reason := mcpUnsupported(m)
		var secretRefs []string
		for _, bind := range m.Bindings {
			if name, ok := secretBinding(bind.Value); ok {
				secretRefs = append(secretRefs, fmt.Sprintf("%s from secret '%s' to %s", bind.Key, name, secretDestination(m)))
				if a.checks != nil {
					problem, err := a.checks.secretProblem(ctx, name)
					if err != nil {
						return nil, err
					}
					if problem != "" {
						*issues = append(*issues, blockIssue(m.Key, fmt.Sprintf("mcp '%s' binding '%s' %s", m.Key, bind.Key, problem)))
					}
				}
				continue
			}
			if mentionsSecret(bind.Value) {
				*issues = append(*issues, blockIssue(m.Key, fmt.Sprintf("mcp '%s' binding '%s' must be ${secret.<name>} alone; "+
					"put any prefix such as 'Bearer ' into the secret's value", m.Key, bind.Key)))
				continue
			}
			refs := setupRefsOf(bind.Value)
			if len(refs) == 0 {
				*issues = append(*issues, blockIssue(m.Key, fmt.Sprintf("mcp '%s' binding '%s' must reference ${setup.<key>} or ${secret.<name>}",
					m.Key, bind.Key)))
			}
			for _, key := range refs {
				if !setupKeys[key] {
					*issues = append(*issues, blockIssue(m.Key, fmt.Sprintf("mcp '%s' binding references unknown setup field '%s'", m.Key, key)))
				}
			}
		}
		if m.JSONSpec != nil && a.shapes.CarriesSecretRef(plainJSON(*m.JSONSpec)) {
			*issues = append(*issues, blockIssue(m.Key, fmt.Sprintf("mcp '%s' json_spec may not hold a secret reference; bind it: ${secret.<name>}", m.Key)))
		}
		for _, key := range jsonSpecSetupRefs(m.JSONSpec) {
			if !setupKeys[key] {
				*issues = append(*issues, blockIssue(m.Key, fmt.Sprintf("mcp '%s' json_spec references unknown setup field '%s'", m.Key, key)))
			}
		}
		if m.Catalog != nil && a.checks != nil {
			found, err := a.checks.catalogMCP(ctx, *m.Catalog)
			if err != nil {
				return nil, err
			}
			switch {
			case found == nil:
				*issues = append(*issues, blockIssue(m.Key, fmt.Sprintf("mcp '%s' names catalog server '%s', which the catalog does not have", m.Key, *m.Catalog)))
			case found.Transport == nil:
				*issues = append(*issues, blockIssue(m.Key, fmt.Sprintf("mcp '%s' names catalog server '%s', which declares no transport", m.Key, *m.Catalog)))
			}
		}
		if reason != "" {
			unsupported[m.Key] = true
			*entities = append(*entities, PreviewEntity{Kind: KindMCP, Key: m.Key, Name: m.Name, Status: StatusUnsupported, Detail: strp(reason)})
			*issues = append(*issues, warnIssue(m.Key, fmt.Sprintf("mcp '%s' will be skipped: %s", m.Key, reason)))
			continue
		}
		if before, ok := a.priorSpec(KindMCP, m.Key).(BundleMCP); ok {
			if change := mcpIdentityChange(before, m); change != "" {
				*issues = append(*issues, blockIssue(m.Key, fmt.Sprintf("mcp '%s' %s, which a redeploy cannot apply; give it a new key", m.Key, change)))
			}
		}
		status, err := a.plan(ctx, KindMCP, m, nil, nil)
		if err != nil {
			return nil, err
		}
		if values, contextSecret := suppliedSecrets(b, m, a.values, suppliedKeys(a.supplied)); status == StatusUnchanged &&
			(len(values) > 0 || contextSecret != nil) { // pragma: allowlist secret
			differ := true
			if a.checks != nil {
				if differ, err = a.checks.secretsDiffer(ctx, a.ids[entityRef{KindMCP, m.Key}], values, contextSecret); err != nil {
					return nil, err
				}
			}
			if differ {
				status = StatusWillUpdate
				a.planned[entityRef{KindMCP, m.Key}] = status
			}
		}
		var detail *string
		if len(secretRefs) > 0 {
			detail = strp(strings.Join(secretRefs, "; "))
		}
		*entities = append(*entities, PreviewEntity{Kind: KindMCP, Key: m.Key, Name: m.Name, Status: status, Detail: detail})
	}
	return unsupported, nil
}

func (a *bundleAnalyzer) analyzeSkills(ctx context.Context, b *Bundle, entities *[]PreviewEntity, issues *[]PreviewIssue) error {
	for _, s := range b.Skills {
		problem, undescribed := skillProblem(a.shapes, s)
		if undescribed {
			*issues = append(*issues, warnIssue(s.Key, fmt.Sprintf("skill '%s' has no description: agents choose a skill by it, so say there what the skill does and when to use it", s.Key)))
		}
		if problem != "" {
			*issues = append(*issues, blockIssue(s.Key, fmt.Sprintf("skill '%s' is not a valid SKILL.md: %s", s.Key, problem)))
		}
		status, err := a.plan(ctx, KindSkill, s, nil, nil)
		if err != nil {
			return err
		}
		var detail *string
		if status == StatusWillUpdate && s.SourceType == "github" {
			status, detail = StatusChangesNotApplied, strp(githubSkillNotApplied)
			a.planned[entityRef{KindSkill, s.Key}] = status
			*issues = append(*issues, warnIssue(s.Key, fmt.Sprintf("skill '%s' changed: %s", s.Key, githubSkillNotApplied)))
		}
		*entities = append(*entities, PreviewEntity{Kind: KindSkill, Key: s.Key, Name: s.Name, Status: status, Detail: detail})
	}
	return nil
}

func (a *bundleAnalyzer) analyzeAgents(b *Bundle, skillKeys, setupKeys, agentKeys, unsupported map[string]bool, issues *[]PreviewIssue) {
	if cycle := taskCycle(b); cycle != nil {
		*issues = append(*issues, blockIssue(cycle[0], cycleText(cycle)))
	}
	for _, ag := range b.Agents {
		if problem := delegateProblem(ag, agentKeys); problem != "" {
			*issues = append(*issues, blockIssue(ag.Key, problem))
		}
		if problem := agentTasksProblem(ag, b.Tasks); problem != "" {
			*issues = append(*issues, blockIssue(ag.Key, problem))
		}
		for _, ref := range ag.Connections {
			kind, known := b.connectionKind(ref)
			switch {
			case !known:
				*issues = append(*issues, blockIssue(ag.Key, fmt.Sprintf("agent '%s' references unknown connection '%s'", ag.Key, ref)))
			case kind == KindMCP && unsupported[ref]:
				*issues = append(*issues, warnIssue(ag.Key, fmt.Sprintf("agent '%s' depends on unsupported mcp '%s'; it will be created without that tool", ag.Key, ref)))
			}
		}
		for _, ref := range ag.Skills {
			if !skillKeys[ref] {
				*issues = append(*issues, blockIssue(ag.Key, fmt.Sprintf("agent '%s' references unknown skill '%s'", ag.Key, ref)))
			}
		}
		if ag.Model == nil || *ag.Model == "" {
			*issues = append(*issues, blockIssue(ag.Key, fmt.Sprintf("agent '%s' has no model", ag.Key)))
		}
		for _, s := range []struct {
			setting string
			value   *string
		}{{"model", ag.Model}, {"client", ag.Client}} {
			for _, key := range setupRefs(s.value) {
				if !setupKeys[key] {
					*issues = append(*issues, blockIssue(ag.Key, fmt.Sprintf("agent '%s' %s references unknown setup field '%s'", ag.Key, s.setting, key)))
				}
			}
		}
	}
}

func agentDeps(b *Bundle, ag BundleAgent) []entityRef {
	deps := b.connectionDeps(ag.Connections)
	for _, ref := range ag.Skills {
		deps = append(deps, entityRef{KindSkill, ref})
	}
	for _, ref := range ag.Delegates {
		deps = append(deps, entityRef{KindAgent, ref})
	}
	return deps
}

// codeTools are the agent's code toolsets with the model instances their
// settings name, setup placeholders resolved; problem when one names none or several.
// A called model is a chat or decision instance.
func codeTools(ctx context.Context, checks deployChecks, ag BundleAgent, values wirejson.Object) ([]catalogapi.BundleTool, string, error) {
	out := make([]catalogapi.BundleTool, 0, len(ag.Toolsets))
	for _, ts := range ag.Toolsets {
		t := catalogapi.BundleTool{Type: "code", Name: ts.Name, Files: ts.Files}
		for _, m := range []struct {
			setting, kind string
			ref           *string
			dst           **string
		}{{"image_model", modelsapi.KindImage, ts.ImageModel, &t.ImageModelID}, {"video_model", modelsapi.KindVideo, ts.VideoModel, &t.VideoModelID}} {
			if m.ref == nil {
				continue
			}
			id, problem, err := checks.modelID(ctx, m.setting, []string{m.kind}, resolvePlaceholders(*m.ref, values))
			if err != nil {
				return nil, "", err
			}
			if problem != "" {
				return nil, fmt.Sprintf("toolset '%s': %s", ts.Name, problem), nil
			}
			*m.dst = &id
		}
		if ts.Models != nil {
			t.Models = []catalogapi.BundleToolModel{}
		}
		for _, m := range ts.Models {
			id, problem, err := checks.modelID(ctx, "models", []string{modelsapi.KindChat, modelsapi.KindDecision}, resolvePlaceholders(m.Name, values))
			if err != nil {
				return nil, "", err
			}
			if problem != "" {
				return nil, fmt.Sprintf("toolset '%s': %s", ts.Name, problem), nil
			}
			tm := catalogapi.BundleToolModel{ModelID: id, ReasoningMaxTokens: intOf(m.ReasoningMaxTokens), MaxTokens: intOf(m.MaxTokens)}
			if m.ReasoningEffort != nil {
				tm.ReasoningEffort = strp(resolvePlaceholders(*m.ReasoningEffort, values))
			}
			t.Models = append(t.Models, tm)
		}
		out = append(out, t)
	}
	return out, "", nil
}

func intOf(n *int64) *int {
	if n == nil {
		return nil
	}
	i := int(*n)
	return &i
}

func (a *bundleAnalyzer) populateAgentEntities(ctx context.Context, b *Bundle, entities *[]PreviewEntity) error {
	order, _ := agentOrder(b.Agents)
	for _, ag := range order {
		status, err := a.plan(ctx, KindAgent, ag, agentDeps(b, ag), nil)
		if err != nil {
			return err
		}
		var detail *string
		if status == StatusUnchanged {
			if status, detail, err = a.modelMoved(ctx, ag); err != nil {
				return err
			}
			a.planned[entityRef{KindAgent, ag.Key}] = status
		}
		*entities = append(*entities, PreviewEntity{Kind: KindAgent, Key: ag.Key, Name: ag.Name, Status: status, Detail: detail})
	}
	return nil
}

func pyBool(b bool) string {
	if b {
		return "True"
	}
	return "False"
}

func (a *bundleAnalyzer) analyzeAutomations(ctx context.Context, b *Bundle, agentKeys, setupKeys map[string]bool, entities *[]PreviewEntity,
	issues *[]PreviewIssue) error {
	for _, auto := range b.Automations {
		if auto.On != nil {
			for _, k := range setupRefsIn(plainJSON(auto.On.Conditions)) {
				if !setupKeys[k] {
					*issues = append(*issues, blockIssue(auto.Key, fmt.Sprintf("automation '%s' conditions reference unknown setup field '%s'", auto.Key, k)))
				}
			}
		}
		agentID, err := a.automationAgentID(ctx, b, auto, agentKeys, issues)
		if err != nil {
			return err
		}
		if err := a.automationStreamIssues(ctx, b, auto, issues); err != nil {
			return err
		}
		status, err := a.plan(ctx, KindAutomation, auto, automationDeps(b, auto), func() (*string, error) {
			if agentID == nil {
				return nil, nil
			}
			var recorded *string
			if a.prior != nil {
				recorded = a.prior.recorded(KindAutomation, auto.Key)
			}
			return a.existence.findTrigger(ctx, triggerName(a.pkg, auto.Key), *agentID, recorded)
		})
		if err != nil {
			return err
		}
		*entities = append(*entities, PreviewEntity{Kind: KindAutomation, Key: auto.Key, Name: auto.Key, Status: status,
			Detail: strp(automationDetail(auto))})
	}
	return nil
}

func (a *bundleAnalyzer) analyzeChannels(ctx context.Context, b *Bundle, agentKeys, setupKeys map[string]bool, entities *[]PreviewEntity,
	issues *[]PreviewIssue) error {
	for _, ch := range b.Channels {
		if !agentKeys[ch.Agent] {
			*issues = append(*issues, blockIssue(ch.Key, fmt.Sprintf("channel '%s' references unknown agent '%s'", ch.Key, ch.Agent)))
		}
		for _, bind := range ch.Bindings {
			for _, key := range setupRefsOf(bind.Value) {
				if !setupKeys[key] {
					*issues = append(*issues, blockIssue(ch.Key, fmt.Sprintf("channel '%s' binding references unknown setup field '%s'", ch.Key, key)))
				}
			}
		}
		if before, ok := a.priorSpec(KindChannel, ch.Key).(BundleChannel); ok && before.Type != ch.Type {
			*issues = append(*issues, blockIssue(ch.Key, fmt.Sprintf("channel '%s' changes type from %s to %s, which a redeploy cannot apply; give it a new key",
				ch.Key, before.Type, ch.Type)))
		}
		status, err := a.plan(ctx, KindChannel, ch, []entityRef{{KindAgent, ch.Agent}}, func() (*string, error) {
			return a.findTrigger(ctx, KindChannel, ch.Key, ch.Agent)
		})
		if err != nil {
			return err
		}
		if (status == StatusUnchanged || status == StatusWillUpdate) && len(ch.Bindings) > 0 {
			var stored map[string]bool
			if id, ok := a.ids[entityRef{KindChannel, ch.Key}]; ok && id != "" {
				if stored, err = a.existence.channelCredentialKeys(ctx, id); err != nil {
					return err
				}
			}
			overlap := false
			for _, bind := range ch.Bindings {
				if _, ok := stored[bind.Key]; ok {
					overlap = true
				}
			}
			if stored != nil && !overlap {
				a.unfinished[ch.Key] = true
				status = StatusWillUpdate
			} else if rewrite := channelCredentials(ch, a.values, suppliedKeys(a.supplied)); len(rewrite) > 0 {
				status = StatusWillUpdate
				var referenced []string
				for _, r := range rewrite {
					if stored[r.Key] {
						referenced = append(referenced, r.Key)
					}
				}
				sort.Strings(referenced)
				if len(referenced) > 0 {
					*issues = append(*issues, secretReferenceIssue(ch.Key, referenced))
				}
			}
			a.planned[entityRef{KindChannel, ch.Key}] = status
		}
		*entities = append(*entities, PreviewEntity{Kind: KindChannel, Key: ch.Key, Name: ch.Name, Status: status,
			Detail: strp(fmt.Sprintf("%s, enabled=%s", ch.Type, pyBool(ch.Enabled)))})
	}
	return nil
}

func (a *bundleAnalyzer) analyzePolicies(ctx context.Context, b *Bundle, agentKeys map[string]bool, entities *[]PreviewEntity,
	issues *[]PreviewIssue) error {
	for _, p := range b.Policies {
		workspaceWide := p.Subject == WorkspaceSubject
		switch {
		case workspaceWide:
			if err := a.checkWorkspacePolicy(ctx, p, issues); err != nil {
				return err
			}
		case p.Effect == "allow":
			*issues = append(*issues, blockIssue(p.Key, policyEffectRefused(p.Key)))
		case !agentKeys[p.Subject]:
			*issues = append(*issues, blockIssue(p.Key, policyStranger(p.Key, p.Subject)))
		}
		if p.BillingCurrency != nil && a.checks != nil {
			if billed := a.checks.billingCurrency(); billed != *p.BillingCurrency {
				*issues = append(*issues, blockIssue(p.Key, fmt.Sprintf("policy '%s' caps spend in %s, but this workspace bills in %s; write the amount in %s",
					p.Key, *p.BillingCurrency, billed, billed)))
			}
		}
		approvers, err := a.approvers(ctx, p)
		if err != nil {
			return err
		}
		for _, s := range approvers.strangers {
			*issues = append(*issues, blockIssue(p.Key, approverProblem(p.Key, s)))
		}
		if len(p.approverRefs()) > 0 {
			a.approverNames[p.Key], a.approverRefs[p.Key] = approvers.names, approvers.refs
		}
		rp := withApprovers(p, approvers)
		if problem := a.shapes.RuleProblem(policyAsRule(rp, placeholderSubjectID)); problem != "" {
			*issues = append(*issues, blockIssue(p.Key, fmt.Sprintf("policy '%s' target '%s' is invalid (%s); it would install but never enforce",
				p.Key, p.Target, problem)))
		} else if a.checks != nil {
			problem, err := a.checks.ceilingProblem(ctx, policyAsRule(rp, placeholderSubjectID))
			if err != nil {
				return err
			}
			if problem != "" {
				*issues = append(*issues, blockIssue(p.Key, fmt.Sprintf("policy '%s' loosens a workspace ceiling (%s); every run it binds would be refused",
					p.Key, problem)))
			}
		}
		taskKey, onTask := policyTask(p)
		if onTask && !slices.ContainsFunc(b.Tasks, func(t BundleTask) bool { return t.Key == taskKey }) {
			*issues = append(*issues, blockIssue(p.Key, fmt.Sprintf("policy '%s' is about task '%s', which is not a task of this bundle", p.Key, taskKey)))
		}
		detail := policyDetail(p, approvers.names)
		status, err := a.plan(ctx, KindPolicy, p, policyDeps(p), func() (*string, error) {
			if onTask {
				id := a.plannedID(KindTask, taskKey)
				if id == nil {
					return nil, nil
				}
				rp.Target = taskTargetPrefix + *id
			}
			if workspaceWide {
				return a.existence.findPolicy(ctx, rp, nil)
			}
			agentID := a.plannedID(KindAgent, p.Subject)
			if agentID == nil {
				return nil, nil
			}
			return a.existence.findPolicy(ctx, rp, agentID)
		})
		if err != nil {
			return err
		}
		*entities = append(*entities, PreviewEntity{Kind: KindPolicy, Key: p.Key, Name: p.Key, Status: status, Detail: &detail})
	}
	return nil
}

// checkWorkspacePolicy blocks a workspace policy the caller may not deploy:
// it binds every agent in the workspace, as a rule written through the policy API does.
func (a *bundleAnalyzer) checkWorkspacePolicy(ctx context.Context, p BundlePolicy, issues *[]PreviewIssue) error {
	if a.checks == nil {
		return nil
	}
	admin, err := a.checks.isAdmin(ctx)
	if err != nil {
		return err
	}
	if !admin {
		*issues = append(*issues, blockIssue(p.Key, fmt.Sprintf("policy '%s' applies to every agent in the workspace; only a workspace admin may deploy it", p.Key)))
	}
	return nil
}

// installRevision is an install as the plan saw it: a later write changes updatedAt.
type installRevision struct{ id, updatedAt string }

// otherInstall is another install of the workspace and what it recorded.
type otherInstall struct {
	id, name string
	result   InstallResult
}

// namedOnceKinds are the kinds the workspace holds one of per name: a stream is
// addressed by its name. Any other kind a bundle may name as another bundle
// does, since its names address its own objects (ADR-0073).
func namedOnceKinds() []EntityKind {
	return []EntityKind{KindStream}
}

// checkOwnership blocks taking what another install owns: linking one of its
// entities, or creating a stream under the name of one it created.
func (a *bundleAnalyzer) checkOwnership(ctx context.Context, entities []PreviewEntity, issues *[]PreviewIssue) error {
	for _, e := range entities {
		creates := e.Status == StatusWillCreate && containsKind(namedOnceKinds(), e.Kind)
		if !creates && e.Status != StatusAlreadyExists {
			continue
		}
		if e.Detail != nil && *e.Detail == existingDetail {
			continue
		}
		id := a.ids[entityRef{e.Kind, e.Key}]
		for _, other := range a.others {
			for _, owned := range other.result.Entities {
				if owned.Kind != e.Kind || !hasID(owned) || !ownedAction(owned.Action) {
					continue
				}
				if (creates && owned.Name != e.Name) || (!creates && *owned.ID != id) {
					continue
				}
				live, err := a.existence.refExists(ctx, owned.Kind, *owned.ID)
				if err != nil {
					return err
				}
				if live {
					*issues = append(*issues, blockIssue(e.Key, fmt.Sprintf("%s '%s' belongs to bundle '%s' (install %s); a bundle owns what it "+
						"creates, so give this one another name or deploy it from that bundle", e.Kind, e.Name, other.name, other.id)))
				}
			}
		}
	}
	return nil
}

// existingDetail is how a plan shows a connection the bundle links but does not own.
const existingDetail = "existing connection of the workspace; linked, never changed by this bundle"

// analyzeExisting plans a connection the bundle links by name: already there,
// or a block when the workspace has none or several under that name.
func (a *bundleAnalyzer) analyzeExisting(ctx context.Context, kind EntityKind, key, name string,
	entities *[]PreviewEntity, issues *[]PreviewIssue) error {
	ref := entityRef{kind, key}
	if a.prior != nil && a.prior.owned(kind, key) != nil {
		*issues = append(*issues, blockIssue(key, fmt.Sprintf("%s '%s' was created by this bundle and cannot become an existing connection; give it a new key", kind, key)))
	}
	status := StatusAlreadyExists
	a.ids[ref] = notYetCreated
	if a.checks != nil {
		id, problem, err := a.checks.existing(ctx, kind, name)
		if err != nil {
			return err
		}
		if problem != "" {
			*issues = append(*issues, blockIssue(key, fmt.Sprintf("%s '%s' %s", kind, key, problem)))
		} else {
			a.ids[ref] = id
		}
	}
	a.planned[ref] = status
	*entities = append(*entities, PreviewEntity{Kind: kind, Key: key, Name: name, Status: status, Detail: strp(existingDetail)})
	return nil
}

// mcpIdentityChange is how m stops being the server before was, "" when a redeploy can update it in place.
func mcpIdentityChange(before, m BundleMCP) string {
	switch {
	case before.Catalog != nil && m.Catalog == nil:
		return fmt.Sprintf("changes from catalog server '%s' to its own spec", *before.Catalog)
	case before.Catalog == nil && m.Catalog != nil:
		return fmt.Sprintf("changes from its own spec to catalog server '%s'", *m.Catalog)
	case m.Catalog != nil && *before.Catalog != *m.Catalog:
		return fmt.Sprintf("changes from catalog server '%s' to '%s'", *before.Catalog, *m.Catalog)
	case m.Catalog != nil:
		return ""
	}
	from, _ := specString(before.JSONSpec, "type")
	to, _ := specString(m.JSONSpec, "type")
	if from != to {
		return fmt.Sprintf("changes transport from %s to %s", from, to)
	}
	return ""
}

// bindsSecret is a value reading a secret setup field.
func bindsSecret(b *Bundle, value string) bool {
	for _, k := range setupRefsOf(value) {
		if f, ok := b.SetupField(k); ok && f.Type == SetupSecret {
			return true
		}
	}
	return false
}

// suppliedSecrets are the secrets this deploy was given for m: binding name
// to resolved value, and the context secret. The fingerprint never sees them,
// so the plan asks whether the instance stores them already.
func suppliedSecrets(b *Bundle, m BundleMCP, values wirejson.Object, supplied map[string]bool) (map[string]string, *string) {
	given := func(v string) (string, bool) {
		for _, k := range setupRefsOf(v) {
			if f, ok := b.SetupField(k); ok && f.Type == SetupSecret && supplied[k] {
				resolved := resolvePlaceholders(v, values)
				return resolved, len(setupRefsOf(resolved)) == 0
			}
		}
		return "", false
	}
	out := map[string]string{}
	for _, bind := range m.Bindings {
		if v, ok := given(bind.Value); ok {
			out[bind.Key] = v
		}
	}
	var contextSecret *string
	if m.ContextSecret != nil {
		if v, ok := given(*m.ContextSecret); ok {
			contextSecret = &v
		}
	}
	return out, contextSecret
}

// modelMoved is will_update for an otherwise unchanged agent whose model name
// resolves to another instance than it did when last written, or to none. A
// record from before model_id has nothing to compare: the agent is unchanged,
// and its next write records the instance.
func (a *bundleAnalyzer) modelMoved(ctx context.Context, ag BundleAgent) (EntityStatus, *string, error) {
	name := modelName(ag, a.values)
	owned := a.prior.owned(KindAgent, ag.Key)
	if name == "" || a.checks == nil || owned == nil || owned.ModelID == nil {
		return StatusUnchanged, nil, nil
	}
	id, problem, err := a.checks.modelID(ctx, "model", []string{modelsapi.KindChat}, name)
	if err != nil {
		return "", nil, err
	}
	switch {
	case problem != "":
		return StatusWillUpdate, nil, nil
	case *owned.ModelID != id:
		return StatusWillUpdate, strp(fmt.Sprintf("model '%s' now names instance %s", name, id)), nil
	}
	return StatusUnchanged, nil, nil
}
