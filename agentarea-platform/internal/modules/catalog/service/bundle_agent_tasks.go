package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	catalogapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/catalog/api"
)

// agentTasksProblem is why the tasks an agent lists cannot be its tools, "" when they can.
func agentTasksProblem(a BundleAgent, tasks []BundleTask) string {
	seen := map[string]bool{}
	for _, k := range a.Tasks {
		if !slices.ContainsFunc(tasks, func(t BundleTask) bool { return t.Key == k }) {
			return fmt.Sprintf("agent '%s' lists task '%s', which is not a task of this bundle", a.Key, k)
		}
		if seen[k] {
			return fmt.Sprintf("agent '%s' lists task '%s' twice", a.Key, k)
		}
		seen[k] = true
	}
	return ""
}

// tasksPending is the fingerprint of an agent whose tasks are not given yet; no spec has it, and one
// left out would be read from the bundle just deployed.
const tasksPending = "tasks-pending"

// listsTasks: the agent has tasks of the bundle, or had some in the last install.
func (in *bundleInstaller) listsTasks(a BundleAgent) bool {
	return len(a.Tasks) > 0 || len(in.agentBefore(a.Key).Tasks) > 0
}

func (in *bundleInstaller) agentBefore(key string) BundleAgent {
	if in.prior == nil {
		return BundleAgent{}
	}
	before, _ := in.prior.spec(KindAgent, key).(BundleAgent)
	return before
}

// taskCycle is the first loop of agents that hand work to each other, by delegating or by running
// each other's tasks; nil when there is none.
func taskCycle(b *Bundle) []string {
	runs := map[string]string{}
	for _, t := range b.Tasks {
		runs[t.Key] = t.Agent
	}
	_, cycle := dependencyOrder(b.Agents, func(a BundleAgent) string { return a.Key }, func(a BundleAgent) []string {
		to := slices.Clone(a.Delegates)
		for _, k := range a.Tasks {
			to = append(to, runs[k])
		}
		return to
	})
	return cycle
}

// movedTaskProblems are why a task an agent has as a tool cannot go to another agent in one deploy:
// the tool carries a grant on the agent, and approvals set on it in the workspace.
func (a *bundleAnalyzer) movedTaskProblems(b *Bundle, issues *[]PreviewIssue) {
	if a.prior == nil {
		return
	}
	for _, t := range b.Tasks {
		before, ok := a.prior.spec(KindTask, t.Key).(BundleTask)
		if !ok || before.Agent == t.Agent || a.plannedID(KindTask, t.Key) == nil {
			continue
		}
		for _, ag := range a.prior.bundle.Agents {
			if slices.Contains(ag.Tasks, t.Key) && a.plannedID(KindAgent, ag.Key) != nil {
				*issues = append(*issues, blockIssue(t.Key, fmt.Sprintf("task '%s' goes from agent '%s' to '%s' while agent '%s' has it as a tool; "+
					"deploy once with it left out of that agent's tasks, then move it", t.Key, before.Agent, t.Agent, ag.Key)))
			}
		}
	}
}

func agentTaskRefs(a BundleAgent) []entityRef {
	refs := make([]entityRef, len(a.Tasks))
	for i, k := range a.Tasks {
		refs[i] = entityRef{KindTask, k}
	}
	return refs
}

// taskTargetPrefix names a saved task in a policy's target; a bundle writes its task's key, the rule
// carries the saved task's id.
const taskTargetPrefix = "tool:task:"

// policyTask is the key of the bundle's task p is about, false when it names none: a pattern and a
// saved task's id stand as written.
func policyTask(p BundlePolicy) (string, bool) {
	key, ok := strings.CutPrefix(p.Target, taskTargetPrefix)
	if !ok || strings.ContainsAny(key, "*?[") {
		return "", false
	}
	if _, err := uuid.Parse(key); err == nil {
		return "", false
	}
	return key, true
}

// policyDeps are what a policy's rule names: its agent and its task.
func policyDeps(p BundlePolicy) []entityRef {
	var deps []entityRef
	if p.Subject != WorkspaceSubject {
		deps = append(deps, entityRef{KindAgent, p.Subject})
	}
	if key, ok := policyTask(p); ok {
		deps = append(deps, entityRef{KindTask, key})
	}
	return deps
}

// agentsWithMovedTasks plans an update of an agent that nothing else changes when a task it lists is
// another saved task now: agents are planned before the tasks they list.
func (a *bundleAnalyzer) agentsWithMovedTasks(b *Bundle, entities []PreviewEntity) {
	for _, ag := range b.Agents {
		ref := entityRef{KindAgent, ag.Key}
		if a.planned[ref] != StatusUnchanged || !a.prior.depsChanged(agentTaskRefs(ag), a.current) {
			continue
		}
		a.planned[ref] = StatusWillUpdate
		for i := range entities {
			if entities[i].Kind == KindAgent && entities[i].Key == ag.Key {
				entities[i].Status = StatusWillUpdate
			}
		}
	}
}

// installAgentTasks gives each agent the tasks it lists. Tasks name the agents that run them, so
// they are written after the agents, and an agent gets its own once both exist. Until then the agent
// is recorded as tasksPending, so a deploy that fails in between does it again.
func (in *bundleInstaller) installAgentTasks(ctx context.Context) error {
	for _, a := range in.pkg.Agents {
		if !in.listsTasks(a) {
			continue
		}
		i := slices.IndexFunc(in.result.Entities, func(e InstalledEntity) bool { return e.Kind == KindAgent && e.Key == a.Key })
		if i < 0 {
			continue
		}
		e := &in.result.Entities[i]
		if e.ID == nil || e.Action == ActionReused || e.Action == ActionSkipped {
			continue
		}
		fingerprint, err := in.fingerprint(a)
		if err != nil {
			return err
		}
		if e.Action != ActionCreated {
			update, err := in.needsUpdate(KindAgent, a, agentTaskRefs(a))
			if err != nil {
				return err
			}
			if !update {
				e.Fingerprint = fingerprint
				continue
			}
			if err := in.authorizeUpdate(ctx, KindAgent, a.Key, *e.ID); err != nil {
				return err
			}
		}
		set := catalogapi.BundleAgentTasks{ManagedIDs: in.linkedBefore(KindTask, in.agentBefore(a.Key).Tasks)}
		for _, k := range a.Tasks {
			if id := in.taskIDs[k]; id != "" {
				set.Tasks = append(set.Tasks, catalogapi.BundleAgentTask{ID: id, Name: in.taskName(k)})
			}
		}
		if e.Action == ActionCreated {
			in.taskAgents = append(in.taskAgents, *e.ID)
		}
		if err := in.setAgentTasks(ctx, a.Key, *e.ID, set); err != nil {
			return err
		}
		e.Fingerprint = fingerprint
		if e.Action != ActionCreated {
			e.Action, in.updatedInPlace = ActionUpdated, true
		}
	}
	return nil
}

func (in *bundleInstaller) taskName(key string) string {
	for _, t := range in.pkg.Tasks {
		if t.Key == key {
			return t.Name
		}
	}
	return key
}

func (in *bundleInstaller) setAgentTasks(ctx context.Context, key, id string, set catalogapi.BundleAgentTasks) error {
	err := in.w.b.d.Agents.SetAgentTasks(ctx, in.w.c, id, set)
	if errors.Is(err, catalogapi.ErrBundleEntityGone) {
		return installError(fmt.Sprintf("agent '%s' disappeared mid-update", key))
	}
	return refusedInstall(err)
}

// undoAgentTasks takes the tasks back from the agents this install gave them: a saved task that is
// an agent's tool cannot be deleted.
func (in *bundleInstaller) undoAgentTasks(ctx context.Context) {
	ids := make([]string, 0, len(in.taskIDs))
	for _, id := range in.taskIDs {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range in.taskAgents {
		if err := in.w.b.d.Agents.SetAgentTasks(ctx, in.w.c, id, catalogapi.BundleAgentTasks{ManagedIDs: ids}); err != nil {
			in.w.b.d.Log.ErrorContext(ctx, "Failed to take tasks back from an agent of a failed bundle install", "agent_id", id, "error", err)
		}
	}
	in.taskAgents = nil
}
