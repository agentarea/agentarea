package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	agentsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/api"
	catalogapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/catalog/api"
)

func (t BundleTask) specKey() string         { return t.Key }
func (t BundleTask) renamedFrom() *string    { return t.RenamedFrom }
func (p BundleProject) specKey() string      { return p.Key }
func (p BundleProject) renamedFrom() *string { return p.RenamedFrom }

func taskDetail(t BundleTask) string {
	if len(t.Steps) == 0 {
		return fmt.Sprintf("runs agent '%s'", t.Agent)
	}
	return fmt.Sprintf("runs %s for agent '%s'", counted(len(t.Steps), "step"), t.Agent)
}

// taskDeps are what t of b needs: the agent that runs it, the one that checks its result, the tasks
// and agents of its steps, and the connections they list.
func taskDeps(b *Bundle, t BundleTask) []entityRef {
	deps := []entityRef{{KindAgent, t.Agent}}
	if t.Acceptance != nil {
		deps = append(deps, entityRef{KindAgent, t.Acceptance.Agent})
	}
	for _, s := range t.Steps {
		if s.Task != "" {
			deps = append(deps, entityRef{KindTask, s.Task})
			continue
		}
		deps = append(deps, entityRef{KindAgent, s.Agent})
		if s.Acceptance != nil {
			deps = append(deps, entityRef{KindAgent, s.Acceptance.Agent})
		}
	}
	return append(deps, b.connectionDeps(t.allConnections())...)
}

// stepsFirst is the bundle's tasks in the order they can be written. Tasks without steps come first,
// as others run them. Among the rest, one that had steps in the last install comes before one that
// had none: it may still hold the other as a step, and a step cannot get steps of its own.
func stepsFirst(tasks []BundleTask, prior *priorInstall) []BundleTask {
	rank := func(t BundleTask) int {
		if len(t.Steps) == 0 {
			return 0
		}
		if prior != nil {
			if before, ok := prior.spec(KindTask, t.Key).(BundleTask); ok && len(before.Steps) > 0 {
				return 1
			}
		}
		return 2
	}
	out := slices.Clone(tasks)
	slices.SortStableFunc(out, func(a, b BundleTask) int { return rank(a) - rank(b) })
	return out
}

// stepHolders blocks a task that has steps while a saved task outside the bundle has it as a step.
func (a *bundleAnalyzer) stepHolders(ctx context.Context, b *Bundle, issues *[]PreviewIssue) error {
	own := map[string]bool{}
	for _, t := range b.Tasks {
		if id := a.plannedID(KindTask, t.Key); id != nil {
			own[*id] = true
		}
	}
	for _, t := range b.Tasks {
		id := a.plannedID(KindTask, t.Key)
		if len(t.Steps) == 0 || id == nil {
			continue
		}
		holders, err := a.existence.tasksWithStep(ctx, *id)
		if err != nil {
			return err
		}
		for _, h := range holders {
			if !own[h.ID] {
				*issues = append(*issues, blockIssue(t.Key, fmt.Sprintf("task '%s' has steps, but saved task '%s', which is not in this bundle, "+
					"has it as a step; delete that saved task or take the step out of it", t.Key, h.Name)))
			}
		}
	}
	return nil
}

// stepsProblem is why t's steps cannot run, "" when they can.
func stepsProblem(t BundleTask, tasks []BundleTask, agentKeys map[string]bool) string {
	steps := make([]agentsapi.TaskStep, len(t.Steps))
	for i, s := range t.Steps {
		steps[i] = agentsapi.TaskStep{Key: s.Key, After: s.After}
		if s.Task == "" {
			if !agentKeys[s.Agent] {
				return fmt.Sprintf("task '%s' step '%s' references unknown agent '%s'", t.Key, s.Key, s.Agent)
			}
			if s.Acceptance != nil && !agentKeys[s.Acceptance.Agent] {
				return fmt.Sprintf("task '%s' step '%s' names unknown acceptance agent '%s'", t.Key, s.Key, s.Acceptance.Agent)
			}
			continue
		}
		j := slices.IndexFunc(tasks, func(o BundleTask) bool { return o.Key == s.Task })
		switch {
		case j < 0:
			return fmt.Sprintf("task '%s' has unknown task '%s' as a step", t.Key, s.Task)
		case len(tasks[j].Steps) > 0:
			return fmt.Sprintf("task '%s' has task '%s' as a step, which has steps of its own; a step is a task without steps", t.Key, s.Task)
		}
	}
	if msg := agentsapi.TaskStepsProblem(steps); msg != "" {
		return fmt.Sprintf("task '%s': %s", t.Key, msg)
	}
	return ""
}

func projectDeps(b *Bundle, p BundleProject) []entityRef {
	out := b.connectionDeps(p.Connections)
	if p.Parent != nil {
		out = append(out, entityRef{KindProject, *p.Parent})
	}
	for _, g := range []struct {
		kind EntityKind
		keys []string
	}{{KindAgent, p.Agents}, {KindSkill, p.Skills}, {KindApp, p.Apps}} {
		for _, k := range g.keys {
			out = append(out, entityRef{g.kind, k})
		}
	}
	return out
}

// parentProblem is why p's parent cannot hold it, "" when it can: the parent
// is another project of the bundle and p is not inside itself.
func parentProblem(p BundleProject, parents map[string]*string) string {
	if p.Parent == nil {
		return ""
	}
	if *p.Parent == p.Key {
		return fmt.Sprintf("project '%s' is its own parent", p.Key)
	}
	if _, ok := parents[*p.Parent]; !ok {
		return fmt.Sprintf("project '%s' names unknown parent project '%s'", p.Key, *p.Parent)
	}
	path := []string{p.Key}
	for at := p.Parent; at != nil && len(path) <= len(parents); at = parents[*at] {
		path = append(path, *at)
		if *at == p.Key {
			return fmt.Sprintf("project '%s' is inside itself: %s", p.Key, strings.Join(path, " -> "))
		}
	}
	return ""
}

// parentsFirst is the bundle's projects ordered so each parent comes before
// the projects inside it; the analyzer has refused a cycle.
func parentsFirst(projects []BundleProject) []BundleProject {
	placed := map[string]bool{}
	out := make([]BundleProject, 0, len(projects))
	for len(out) < len(projects) {
		before := len(out)
		for _, p := range projects {
			if !placed[p.Key] && (p.Parent == nil || placed[*p.Parent]) {
				placed[p.Key] = true
				out = append(out, p)
			}
		}
		if len(out) == before {
			return projects
		}
	}
	return out
}

func projectDetail(p BundleProject) string {
	var parts []string
	for _, g := range []struct {
		n    int
		noun string
	}{{len(p.Agents), "agent"}, {len(p.Connections), "connection"}, {len(p.Skills), "skill"}, {len(p.Apps), "app"}} {
		if g.n > 0 {
			parts = append(parts, counted(g.n, g.noun))
		}
	}
	if len(parts) == 0 {
		return "groups nothing yet"
	}
	return strings.Join(parts, ", ")
}

func (a *bundleAnalyzer) analyzeTasks(ctx context.Context, b *Bundle, agentKeys map[string]bool, entities *[]PreviewEntity, issues *[]PreviewIssue) error {
	for _, t := range stepsFirst(b.Tasks, a.prior) {
		if !agentKeys[t.Agent] {
			*issues = append(*issues, blockIssue(t.Key, fmt.Sprintf("task '%s' references unknown agent '%s'", t.Key, t.Agent)))
		}
		if t.Acceptance != nil && !agentKeys[t.Acceptance.Agent] {
			*issues = append(*issues, blockIssue(t.Key, fmt.Sprintf("task '%s' names unknown acceptance agent '%s'", t.Key, t.Acceptance.Agent)))
		}
		for _, k := range t.allConnections() {
			if _, ok := b.connectionKind(k); !ok {
				*issues = append(*issues, blockIssue(t.Key, fmt.Sprintf("task '%s' references unknown connection '%s'", t.Key, k)))
			}
		}
		if msg := stepsProblem(t, b.Tasks, agentKeys); msg != "" {
			*issues = append(*issues, blockIssue(t.Key, msg))
		}
		status, err := a.plan(ctx, KindTask, t, taskDeps(b, t), nil)
		if err != nil {
			return err
		}
		*entities = append(*entities, PreviewEntity{Kind: KindTask, Key: t.Key, Name: t.Name, Status: status, Detail: strp(taskDetail(t))})
	}
	return a.stepHolders(ctx, b, issues)
}

func (a *bundleAnalyzer) analyzeProjects(ctx context.Context, b *Bundle, keys map[EntityKind]map[string]bool, entities *[]PreviewEntity,
	issues *[]PreviewIssue) error {
	parents := map[string]*string{}
	for _, p := range b.Projects {
		parents[p.Key] = p.Parent
	}
	for _, p := range b.Projects {
		if msg := parentProblem(p, parents); msg != "" {
			*issues = append(*issues, blockIssue(p.Key, msg))
		}
		for _, g := range []struct {
			label string
			refs  []string
			known func(string) bool
		}{
			{"agent", p.Agents, func(k string) bool { return keys[KindAgent][k] }},
			{"connection", p.Connections, func(k string) bool { _, ok := b.connectionKind(k); return ok }},
			{"skill", p.Skills, func(k string) bool { return keys[KindSkill][k] }},
			{"app", p.Apps, func(k string) bool { return slices.ContainsFunc(b.Apps, func(x BundleApp) bool { return x.Key == k }) }},
		} {
			for _, ref := range g.refs {
				if !g.known(ref) {
					*issues = append(*issues, blockIssue(p.Key, fmt.Sprintf("project '%s' references unknown %s '%s'", p.Key, g.label, ref)))
				}
			}
		}
		status, err := a.plan(ctx, KindProject, p, projectDeps(b, p), nil)
		if err != nil {
			return err
		}
		*entities = append(*entities, PreviewEntity{Kind: KindProject, Key: p.Key, Name: p.Name, Status: status, Detail: strp(projectDetail(p))})
	}
	return nil
}

// taskMissing is why t cannot be written: what it runs that this deploy did not create; "" when it can.
func (in *bundleInstaller) taskMissing(t BundleTask) string {
	for _, d := range taskDeps(in.pkg, t) {
		id := map[EntityKind]string{KindAgent: in.agentIDs[d.key], KindTask: in.taskIDs[d.key],
			KindMCP: in.mcpIDs[d.key], KindOpenAPI: in.openapiIDs[d.key]}[d.kind]
		if id == "" {
			return fmt.Sprintf("%s '%s' was not created", d.kind, d.key)
		}
	}
	return ""
}

func (in *bundleInstaller) taskAcceptance(a *BundleAcceptance) *catalogapi.BundleTaskAcceptance {
	if a == nil {
		return nil
	}
	return &catalogapi.BundleTaskAcceptance{AgentID: in.agentIDs[a.Agent], Repairs: a.Repairs}
}

func (in *bundleInstaller) taskSpec(t BundleTask) catalogapi.BundleTaskSpec {
	spec := catalogapi.BundleTaskSpec{Name: t.Name, Prompt: resolvePlaceholders(t.Prompt, in.values), AgentID: in.agentIDs[t.Agent],
		Parameters: in.taskParameters(t.Parameters, t.Connections), Acceptance: in.taskAcceptance(t.Acceptance)}
	for _, s := range t.Steps {
		step := catalogapi.BundleTaskStep{Key: s.Key, After: s.After}
		if s.Task != "" {
			step.TaskID = in.taskIDs[s.Task]
		} else {
			step.AgentID, step.Prompt = in.agentIDs[s.Agent], resolvePlaceholders(s.Prompt, in.values)
			step.Parameters, step.Acceptance = in.taskParameters(s.Parameters, s.Connections), in.taskAcceptance(s.Acceptance)
		}
		spec.Steps = append(spec.Steps, step)
	}
	return spec
}

func (in *bundleInstaller) installTasks(ctx context.Context) error {
	w := in.w
	tk := w.b.d.Tasks
	in.taskIDs = map[string]string{}
	for _, t := range stepsFirst(in.pkg.Tasks, in.prior) {
		if missing := in.taskMissing(t); missing != "" {
			if err := in.addSkipped(KindTask, t.Key, t.Name, missing); err != nil {
				return err
			}
			continue
		}
		detail := taskDetail(t)
		fp, err := in.fingerprint(t)
		if err != nil {
			return err
		}
		id, _, err := in.owned(ctx, KindTask, t.Key)
		if err != nil {
			return err
		}
		if id != nil {
			update, err := in.needsUpdate(KindTask, t, taskDeps(in.pkg, t))
			if err != nil {
				return err
			}
			action := ActionUnchanged
			if update {
				if err := in.authorizeUpdate(ctx, KindTask, t.Key, *id); err != nil {
					return err
				}
				err := tk.UpdateTask(ctx, w.c, *id, in.taskSpec(t))
				if errors.Is(err, catalogapi.ErrBundleEntityGone) {
					return installError(fmt.Sprintf("task '%s' disappeared mid-update", t.Key))
				}
				if err := refusedInstall(err); err != nil {
					return err
				}
				in.updatedInPlace = true
				action = ActionUpdated
			}
			in.taskIDs[t.Key] = *id
			in.add(InstalledEntity{Kind: KindTask, Key: t.Key, Name: t.Name, Action: action, ID: id, Detail: &detail, Fingerprint: fp})
			continue
		}
		reused, err := in.reused(ctx, KindTask, t.Key)
		if err != nil {
			return err
		}
		if reused != nil {
			in.taskIDs[t.Key] = *reused
			in.add(reusedEntity(KindTask, t.Key, t.Name, *reused))
			continue
		}
		made, err := tk.CreateTask(ctx, w.c, in.taskSpec(t))
		if err != nil {
			return refusedInstall(err)
		}
		in.track(fmt.Sprintf("task '%s'", t.Name), func(ctx context.Context) error { return tk.DeleteTask(ctx, w.c, made) })
		in.taskIDs[t.Key] = made
		in.add(InstalledEntity{Kind: KindTask, Key: t.Key, Name: t.Name, Action: ActionCreated, ID: &made, Detail: &detail, Fingerprint: fp})
	}
	return nil
}

// projectSpec is p of bundle b with the ids its keys resolve to; ids reads
// them from this deploy's writes, or from what the last install linked.
func projectSpec(b *Bundle, p BundleProject, ids func(EntityKind, []string) []string) catalogapi.BundleProjectSpec {
	out := catalogapi.BundleProjectSpec{Name: p.Name, Instructions: p.Instructions, AgentIDs: ids(KindAgent, p.Agents),
		ConnectionIDs: append(ids(KindMCP, b.connectionRefs(p.Connections, KindMCP)), ids(KindOpenAPI, b.connectionRefs(p.Connections, KindOpenAPI))...),
		SkillIDs:      ids(KindSkill, p.Skills)}
	// An app is a connection: its members open it as they use one.
	out.ConnectionIDs = append(out.ConnectionIDs, ids(KindApp, p.Apps)...)
	if p.Description != "" {
		out.Description = strp(p.Description)
	}
	if p.Parent != nil {
		if got := ids(KindProject, []string{*p.Parent}); len(got) == 1 {
			out.ParentID = &got[0]
		}
	}
	return out
}

func (in *bundleInstaller) linkedNow(kind EntityKind, keys []string) []string {
	byKind := map[EntityKind]map[string]string{KindAgent: in.agentIDs, KindMCP: in.mcpIDs, KindOpenAPI: in.openapiIDs, KindSkill: in.skillIDs,
		KindProject: in.projectIDs, KindApp: in.appIDs}[kind]
	out := []string{}
	for _, k := range keys {
		if id, ok := byKind[k]; ok {
			out = append(out, id)
		}
	}
	return out
}

func (in *bundleInstaller) installProjects(ctx context.Context) error {
	w := in.w
	pj := w.b.d.Projects
	in.projectIDs = map[string]string{}
	for _, p := range parentsFirst(in.pkg.Projects) {
		detail := projectDetail(p)
		fp, err := in.fingerprint(p)
		if err != nil {
			return err
		}
		spec := projectSpec(in.pkg, p, in.linkedNow)
		id, _, err := in.owned(ctx, KindProject, p.Key)
		if err != nil {
			return err
		}
		if id != nil {
			update, err := in.needsUpdate(KindProject, p, projectDeps(in.pkg, p))
			if err != nil {
				return err
			}
			action := ActionUnchanged
			if update {
				if err := in.authorizeUpdate(ctx, KindProject, p.Key, *id); err != nil {
					return err
				}
				var managed catalogapi.BundleProjectSpec
				if before, ok := in.prior.spec(KindProject, p.Key).(BundleProject); ok {
					managed = projectSpec(&in.prior.bundle, before, in.linkedBefore)
				}
				err := pj.UpdateProject(ctx, w.c, *id, spec, managed)
				if errors.Is(err, catalogapi.ErrBundleEntityGone) {
					return installError(fmt.Sprintf("project '%s' disappeared mid-update", p.Key))
				}
				if err := refusedInstall(err); err != nil {
					return err
				}
				in.updatedInPlace = true
				action = ActionUpdated
			}
			in.projectIDs[p.Key] = *id
			in.add(InstalledEntity{Kind: KindProject, Key: p.Key, Name: p.Name, Action: action, ID: id, Detail: &detail, Fingerprint: fp})
			continue
		}
		reused, err := in.reused(ctx, KindProject, p.Key)
		if err != nil {
			return err
		}
		if reused != nil {
			in.projectIDs[p.Key] = *reused
			in.add(reusedEntity(KindProject, p.Key, p.Name, *reused))
			continue
		}
		made, err := pj.CreateProject(ctx, w.c, spec)
		if err != nil {
			return refusedInstall(err)
		}
		in.projectIDs[p.Key] = made
		in.track(fmt.Sprintf("project '%s'", p.Name), func(ctx context.Context) error { return pj.DeleteProject(ctx, w.c, made) })
		in.add(InstalledEntity{Kind: KindProject, Key: p.Key, Name: p.Name, Action: ActionCreated, ID: &made, Detail: &detail, Fingerprint: fp})
	}
	return nil
}

// bundleTask is the bundle's task auto runs, false when it runs none of them.
func bundleTask(b *Bundle, auto BundleAutomation) (BundleTask, bool) {
	if auto.Task == nil {
		return BundleTask{}, false
	}
	for _, t := range b.Tasks {
		if t.Key == *auto.Task {
			return t, true
		}
	}
	return BundleTask{}, false
}

// automationAgent is the agent key auto runs: its task's, else its own; "" for a workspace's saved task.
func automationAgent(b *Bundle, auto BundleAutomation) string {
	if t, ok := bundleTask(b, auto); ok {
		return t.Agent
	}
	if auto.Task != nil {
		return ""
	}
	return auto.Agent
}

func strangerTask(auto BundleAutomation) string {
	return fmt.Sprintf("automation '%s' runs task '%s', which is neither a task of this bundle nor a saved task of the workspace", auto.Key, *auto.Task)
}

// automationAgentID is the agent auto's trigger runs, nil when this deploy
// creates it; it blocks a task or agent the plan cannot bind.
func (a *bundleAnalyzer) automationAgentID(ctx context.Context, b *Bundle, auto BundleAutomation, agentKeys map[string]bool,
	issues *[]PreviewIssue) (*string, error) {
	block := func(format string, args ...any) {
		*issues = append(*issues, blockIssue(auto.Key, fmt.Sprintf(format, args...)))
	}
	if t, ok := bundleTask(b, auto); ok {
		if auto.Agent != "" && auto.Agent != t.Agent {
			block("automation '%s' runs task '%s', whose agent is '%s', not '%s'", auto.Key, t.Key, t.Agent, auto.Agent)
		}
		return a.plannedID(KindAgent, t.Agent), nil
	}
	if auto.Task == nil {
		if !agentKeys[auto.Agent] {
			block("automation '%s' references unknown agent '%s'", auto.Key, auto.Agent)
		}
		return a.plannedID(KindAgent, auto.Agent), nil
	}
	if a.checks == nil {
		return nil, nil
	}
	refs, err := a.existence.taskNamed(ctx, *auto.Task)
	if err != nil {
		return nil, err
	}
	switch len(refs) {
	case 0:
		block("%s", strangerTask(auto))
		return nil, nil
	case 1:
	default:
		block("automation '%s' runs task '%s', but %d saved tasks have that name; rename one", auto.Key, *auto.Task, len(refs))
		return nil, nil
	}
	if auto.Agent != "" {
		if id := a.plannedID(KindAgent, auto.Agent); id == nil || *id != refs[0].AgentID {
			block("automation '%s' runs saved task '%s', whose agent is %s, not '%s'", auto.Key, *auto.Task, refs[0].AgentID, auto.Agent)
		}
	}
	return &refs[0].AgentID, nil
}

// automationTarget is the agent and saved task auto's trigger runs; ok false when the agent was not created.
func (in *bundleInstaller) automationTarget(ctx context.Context, auto BundleAutomation) (agentID string, taskID *string, ok bool, err error) {
	if auto.Task == nil {
		agentID, ok = in.agentIDs[auto.Agent]
		return agentID, nil, ok, nil
	}
	if t, isBundle := bundleTask(in.pkg, auto); isBundle {
		id, created := in.taskIDs[t.Key]
		agentID, ok = in.agentIDs[t.Agent]
		return agentID, &id, ok && created, nil
	}
	refs, err := in.w.b.d.Tasks.TaskNamed(ctx, in.w.c, *auto.Task)
	if err != nil {
		return "", nil, false, err
	}
	if len(refs) != 1 {
		msg := strangerTask(auto)
		return "", nil, false, installError(msg, blockIssue(auto.Key, msg))
	}
	return refs[0].AgentID, &refs[0].ID, true, nil
}
