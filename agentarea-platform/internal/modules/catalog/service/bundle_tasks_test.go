package service

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	catalogapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/catalog/api"
)

type fakeBundleTasks struct {
	log   *deployLog
	names map[string]string
	// agents are the agent of each saved task the workspace had before the deploy.
	agents map[string]string
	// steps are the tasks each saved task has as steps.
	steps map[string][]string
	n     int
	fail  error
}

func (f *fakeBundleTasks) TasksWithStep(_ context.Context, _ authn.Caller, id string) ([]catalogapi.BundleTaskHolder, error) {
	var out []catalogapi.BundleTaskHolder
	for holder, steps := range f.steps {
		if slices.Contains(steps, id) {
			out = append(out, catalogapi.BundleTaskHolder{ID: holder, Name: f.names[holder]})
		}
	}
	return out, nil
}

func (f *fakeBundleTasks) TaskNamed(_ context.Context, _ authn.Caller, name string) ([]catalogapi.BundleTaskRef, error) {
	var out []catalogapi.BundleTaskRef
	for id, n := range f.names {
		if n == name {
			out = append(out, catalogapi.BundleTaskRef{ID: id, AgentID: f.agents[id]})
		}
	}
	return out, nil
}

func (f *fakeBundleTasks) TaskName(_ context.Context, _ authn.Caller, id string) (string, bool, error) {
	n, ok := f.names[id]
	return n, ok, nil
}
func (f *fakeBundleTasks) CreateTask(_ context.Context, _ authn.Caller, s catalogapi.BundleTaskSpec) (string, error) {
	f.n++
	id := fmt.Sprintf("task-%d", f.n)
	f.names[id] = s.Name
	f.log.add("create task %s %s for %s prompt=%q params=%v", id, s.Name, s.AgentID, s.Prompt, s.Parameters)
	if s.Acceptance != nil {
		f.log.add("task %s acceptance %s repairs=%d", id, s.Acceptance.AgentID, s.Acceptance.Repairs)
	}
	for _, st := range s.Steps {
		if st.TaskID == "" {
			f.log.add("task %s step %s asks %s prompt=%q params=%v check=%+v after %v", id, st.Key, st.AgentID, st.Prompt, st.Parameters, st.Acceptance, st.After)
			continue
		}
		f.log.add("task %s step %s runs %s after %v", id, st.Key, st.TaskID, st.After)
	}
	return id, nil
}
func (f *fakeBundleTasks) UpdateTask(_ context.Context, _ authn.Caller, id string, s catalogapi.BundleTaskSpec) error {
	if f.fail != nil {
		return f.fail
	}
	f.log.add("update task %s %s for %s prompt=%q", id, s.Name, s.AgentID, s.Prompt)
	return nil
}
func (f *fakeBundleTasks) DeleteTask(_ context.Context, _ authn.Caller, id string) error {
	delete(f.names, id)
	f.log.add("delete task %s", id)
	return nil
}

type fakeBundleProjects struct {
	log   *deployLog
	names map[string]string
	n     int
}

func (f *fakeBundleProjects) ProjectName(_ context.Context, _ authn.Caller, id string) (string, bool, error) {
	n, ok := f.names[id]
	return n, ok, nil
}

func projectText(s catalogapi.BundleProjectSpec) string {
	sorted := func(l []string) string {
		out := append([]string{}, l...)
		sort.Strings(out)
		return strings.Join(out, ",")
	}
	out := fmt.Sprintf("%s agents[%s] conn[%s] skills[%s]", s.Name, sorted(s.AgentIDs), sorted(s.ConnectionIDs), sorted(s.SkillIDs))
	if s.ParentID != nil {
		out += " in " + *s.ParentID
	}
	return out
}

func (f *fakeBundleProjects) CreateProject(_ context.Context, _ authn.Caller, s catalogapi.BundleProjectSpec) (string, error) {
	f.n++
	id := fmt.Sprintf("project-%d", f.n)
	f.names[id] = s.Name
	f.log.add("create project %s %s", id, projectText(s))
	return id, nil
}
func (f *fakeBundleProjects) UpdateProject(_ context.Context, _ authn.Caller, id string, s, managed catalogapi.BundleProjectSpec) error {
	f.log.add("update project %s %s managed %s", id, projectText(s), projectText(managed))
	return nil
}
func (f *fakeBundleProjects) DeleteProject(_ context.Context, _ authn.Caller, id string) error {
	delete(f.names, id)
	f.log.add("delete project %s", id)
	return nil
}

const tasksBundle = `
name: ops
skills:
  - {key: notes, name: Notes, content: "---\nname: notes\ndescription: n\n---\nBody"}
agents:
  - {key: triage, name: Triage, model: us-model, skills: [notes]}
  - {key: writer, name: Writer, model: us-model}
tasks:
  - {key: weekly-report, name: Weekly report, agent: writer, prompt: "Write the weekly report", parameters: {week: current}}
projects:
  - {key: support, name: Support, description: Inbound work, agents: [triage, writer], skills: [notes]}
`

func TestLoadTasksAndProjectsFromAFolder(t *testing.T) {
	b, issues, err := LoadBundleFolder(StrPairs{
		{EntryFile, "schema_version: 2\nname: ops\nagents:\n  include: agents/*.md\ntasks:\n  include: tasks/*.md\n" +
			"projects:\n  include: projects/*.yaml\n  sales:\n    agents: [triage]\n"},
		{"agents/triage.md", "---\nname: triage\nmodel: us-model\n---\nTriage."},
		{"tasks/weekly-report.md", "---\nname: weekly-report\ndisplay_name: Weekly report\nagent: triage\nparameters: {week: current}\n---\nWrite the weekly report.\n"},
		{"projects/support.yaml", "name: support\ndisplay_name: Support\ndescription: Inbound work\ninstructions: Be kind\nagents: [triage]\n"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 0 {
		t.Fatalf("issues = %+v", issues)
	}
	task := b.Tasks[0]
	if len(b.Tasks) != 1 || task.Key != "weekly-report" || task.Name != "Weekly report" || task.Agent != "triage" || task.Prompt != "Write the weekly report." {
		t.Fatalf("tasks = %+v", b.Tasks)
	}
	if len(b.Projects) != 2 || b.Projects[0].Key != "sales" || b.Projects[1].Name != "Support" || *b.Projects[1].Instructions != "Be kind" ||
		!reflect.DeepEqual(b.Projects[1].Agents, []string{"triage"}) {
		t.Fatalf("projects = %+v", b.Projects)
	}
	for _, c := range []struct{ name, file, want string }{
		{"no agent", "---\nname: t\n---\nGo", "task 't' needs agent, the key of the agent it runs"},
		{"no prompt", "---\nname: t\nagent: triage\n---\n", "task 't' needs a prompt: the body of the file"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, _, err := LoadBundleFolder(StrPairs{{EntryFile, "schema_version: 2\nname: ops\nagents:\n  include: agents/*.md\ntasks:\n  include: tasks/*.md\n"},
				{"agents/triage.md", "---\nname: triage\nmodel: m\n---\n"}, {"tasks/t.md", c.file}})
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestTaskAndProjectPlanChecksReferences(t *testing.T) {
	f := newDeployFixture(t)
	p := analyzeWith(t, f, tasksBundle, nil)
	if len(p.Issues) != 0 {
		t.Fatalf("issues = %+v", p.Issues)
	}
	var got []string
	for _, e := range p.Entities {
		if e.Kind == KindTask || e.Kind == KindProject {
			got = append(got, fmt.Sprintf("%s:%s:%s:%s", e.Kind, e.Key, e.Status, *e.Detail))
		}
	}
	want := []string{"task:weekly-report:will_create:runs agent 'writer'", "project:support:will_create:2 agents, 1 skill"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("entities = %q", got)
	}
	p = analyzeWith(t, f, `
name: ops
agents: [{key: a, name: A, model: us-model}]
tasks: [{key: t, name: T, agent: ghost, prompt: go}]
projects: [{key: p, name: P, agents: [a, ghost], connections: [none], skills: [nope]}]
`, nil)
	wantBlocks := []string{
		"task 't' references unknown agent 'ghost'",
		"project 'p' references unknown agent 'ghost'",
		"project 'p' references unknown connection 'none'",
		"project 'p' references unknown skill 'nope'",
	}
	if got := blockMessages(p); !reflect.DeepEqual(got, wantBlocks) {
		t.Fatalf("blocks = %q", got)
	}
}

func TestTaskAndProjectInstallAndRedeploy(t *testing.T) {
	f := newDeployFixture(t)
	b := mustParse(t, tasksBundle)
	_, res, err := f.install(t, &b, nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range f.log.calls {
		if strings.Contains(c, "task") || strings.Contains(c, "project") {
			got = append(got, c)
		}
	}
	want := []string{
		`create task task-1 Weekly report for agent-3 prompt="Write the weekly report" params=map[week:current]`,
		"create project project-1 Support agents[agent-2,agent-3] conn[] skills[skill-1]",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("calls = %q", got)
	}
	prior := &priorInstall{bundle: b, result: res}
	changed := mustParse(t, strings.NewReplacer("agents: [triage, writer]", "agents: [triage]", `prompt: "Write the weekly report"`,
		`prompt: "Write the monthly report"`).Replace(tasksBundle))
	f.log.calls = nil
	in := &bundleInstaller{w: f.w, approved: map[entityRef]bool{{KindTask, "weekly-report"}: true, {KindProject, "support"}: true}}
	if _, err := in.install(context.Background(), &changed, wirejson.Object{}, prior, nil); err != nil {
		t.Fatal(err)
	}
	want = []string{
		`update task task-1 Weekly report for agent-3 prompt="Write the monthly report"`,
		"update project project-1 Support agents[agent-2] conn[] skills[skill-1] managed Support agents[agent-2,agent-3] conn[] skills[skill-1]",
	}
	if !reflect.DeepEqual(f.log.calls, want) {
		t.Fatalf("calls = %q", f.log.calls)
	}
	if !reflect.DeepEqual(f.edits[len(f.edits)-1:], []string{"task_definition:task-1"}) {
		t.Errorf("edit checks = %v (a project's routes check no edit)", f.edits)
	}
}

const taskScheduleBundle = `
name: ops
agents:
  - {key: writer, name: Writer, model: us-model}
tasks:
  - {key: weekly-report, name: Weekly report, agent: writer, prompt: "Write the weekly report"}
automations:
  - {key: monday, task: weekly-report, cron: "0 9 * * 1", parameters: {week: last}}
  - {key: nightly, agent: writer, cron: "0 2 * * *", prompt: Sweep}
`

func TestScheduleRunsASavedTask(t *testing.T) {
	b, issues, err := LoadBundleFolder(StrPairs{
		{EntryFile, "schema_version: 2\nname: ops\nagents:\n  include: agents/*.md\ntasks:\n  include: tasks/*.md\nschedules:\n  include: schedules/*.md\n"},
		{"agents/writer.md", "---\nname: writer\nmodel: us-model\n---\n"},
		{"tasks/weekly-report.md", "---\nname: weekly-report\nagent: writer\n---\nWrite the weekly report"},
		{"schedules/monday.md", "---\nname: monday\ntask: weekly-report\ncron: '0 9 * * 1'\nparameters: {week: last}\n---\n"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if a := b.Automations[0]; len(issues) != 0 || a.Task == nil || *a.Task != "weekly-report" || a.Agent != "" || a.Prompt != "" {
		t.Fatalf("automation = %+v, issues %+v", a, issues)
	}
	for _, c := range []struct{ name, file, want string }{
		{"body", "---\nname: s\ntask: weekly-report\ncron: '0 9 * * 1'\n---\nGo", "schedule 's' runs task 'weekly-report', whose prompt it is; leave the body empty"},
		{"neither", "---\nname: s\ncron: '0 9 * * 1'\n---\nGo", "schedule 's' needs agent, the key of the agent it runs, or task, the saved task it runs"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, _, err := LoadBundleFolder(StrPairs{{EntryFile, "schema_version: 2\nname: ops\nagents:\n  include: agents/*.md\nschedules:\n  include: schedules/*.md\n"},
				{"agents/writer.md", "---\nname: writer\nmodel: m\n---\n"}, {"schedules/s.md", c.file}})
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v", err)
			}
		})
	}
	if _, err := ParseBundle("name: x\nautomations: [{key: s, task: t, agent: a, prompt: go, cron: '* * * * *'}]\n"); err == nil ||
		!strings.Contains(err.Error(), "automation 's' runs task 't' or is asked prompt, not both") {
		t.Fatalf("task and prompt: %v", err)
	}
}

func TestTaskSchedulePlanChecksTheTaskAndItsAgent(t *testing.T) {
	f := newDeployFixture(t)
	p := analyzeWith(t, f, taskScheduleBundle, nil)
	if len(p.Issues) != 0 {
		t.Fatalf("issues = %+v", p.Issues)
	}
	for _, e := range p.Entities {
		if e.Key == "monday" && *e.Detail != "cron '0 9 * * 1' (UTC), enabled=False; runs task weekly-report" {
			t.Fatalf("detail = %q", *e.Detail)
		}
	}
	f.agents.live["agent-legacy"] = true
	f.tasks.names["task-old"], f.tasks.agents = "Old report", map[string]string{"task-old": "agent-legacy"}
	p = analyzeWith(t, f, `
name: ops
agents:
  - {key: writer, name: Writer, model: us-model}
  - {key: editor, name: Editor, model: us-model}
tasks:
  - {key: weekly-report, name: Weekly report, agent: writer, prompt: go}
automations:
  - {key: a, task: weekly-report, agent: editor, cron: "0 9 * * 1"}
  - {key: b, task: ghost, cron: "0 9 * * 1"}
  - {key: c, task: Old report, cron: "0 9 * * 1"}
`, nil)
	want := []string{
		"automation 'a' runs task 'weekly-report', whose agent is 'writer', not 'editor'",
		"automation 'b' runs task 'ghost', which is neither a task of this bundle nor a saved task of the workspace",
	}
	if got := blockMessages(p); !reflect.DeepEqual(got, want) {
		t.Fatalf("blocks = %q", got)
	}
}

func TestTaskScheduleInstallsAndSwitchesModeInPlace(t *testing.T) {
	f := newDeployFixture(t)
	b := mustParse(t, taskScheduleBundle)
	_, res, err := f.install(t, &b, nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range f.log.calls {
		if strings.HasPrefix(c, "create schedule") || strings.HasPrefix(c, "create task") {
			got = append(got, c)
		}
	}
	want := []string{
		`create task task-1 Weekly report for agent-1 prompt="Write the weekly report" params=map[]`,
		`create schedule ops:monday runs task task-1 for agent-1 params=map[week:last] text=""`,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("calls = %q", got)
	}
	changed := mustParse(t, strings.Replace(taskScheduleBundle, `{key: monday, task: weekly-report, cron: "0 9 * * 1", parameters: {week: last}}`,
		`{key: monday, agent: writer, cron: "0 9 * * 1", prompt: "Write it yourself"}`, 1))
	prior := &priorInstall{bundle: b, result: res}
	p, err := (&bundleAnalyzer{existence: f.w, checks: f.w, prior: prior, shapes: fakeShapes{}, supplied: wirejson.Object{}}).analyze(context.Background(), &changed)
	if err != nil || len(p.Blocks()) != 0 {
		t.Fatalf("plan = %+v, %v (the runtime switches a trigger between task and prompt)", p.Issues, err)
	}
	in := &bundleInstaller{w: f.w, approved: map[entityRef]bool{{KindAutomation, "monday"}: true}}
	if _, err := in.install(context.Background(), &changed, wirejson.Object{}, prior, nil); err != nil {
		t.Fatal(err)
	}
	u := f.triggers.updates[len(f.triggers.updates)-1]
	if !u.TaskDefinitionSet || u.TaskDefinitionID != nil || u.Text != "Write it yourself" || u.AgentID != "agent-1" {
		t.Fatalf("update = %+v", u)
	}
}

func TestTaskAcceptanceFromAFolder(t *testing.T) {
	load := func(front string) (Bundle, error) {
		b, _, err := LoadBundleFolder(StrPairs{
			{EntryFile, "schema_version: 2\nname: ops\nagents:\n  include: agents/*.md\ntasks:\n  include: tasks/*.md\n"},
			{"agents/writer.md", "---\nname: writer\nmodel: m\n---\nWrite."},
			{"agents/checker.md", "---\nname: checker\nmodel: m\n---\nCheck."},
			{"tasks/t.md", "---\nname: t\nagent: writer\n" + front + "---\nGo\n"},
		})
		return b, err
	}
	b, err := load("acceptance: {agent: checker, repairs: 3}\n")
	if err != nil {
		t.Fatal(err)
	}
	if got := b.Tasks[0].Acceptance; got == nil || got.Agent != "checker" || got.Repairs != 3 {
		t.Fatalf("acceptance = %+v", got)
	}
	if b, err = load("acceptance: {agent: checker}\n"); err != nil || b.Tasks[0].Acceptance.Repairs != 2 {
		t.Fatalf("repairs default = %+v %v", b.Tasks[0].Acceptance, err)
	}
	if b, err = load(""); err != nil || b.Tasks[0].Acceptance != nil {
		t.Fatalf("no acceptance = %+v %v", b.Tasks[0].Acceptance, err)
	}
	for _, front := range []string{"acceptance: {repairs: 1}\n", "acceptance: {agent: checker, repairs: 6}\n",
		"acceptance: {agent: checker, repairs: -1}\n", "acceptance: {agent: checker, extra: 1}\n", "acceptance: checker\n"} {
		if _, err := load(front); err == nil {
			t.Errorf("%q was accepted", front)
		}
	}
}

func TestTaskAcceptanceNamesAnAgentOfTheBundle(t *testing.T) {
	f := newDeployFixture(t)
	bad := strings.Replace(tasksBundle, `prompt: "Write the weekly report",`, `prompt: "Write the weekly report", acceptance: {agent: ghost},`, 1)
	p := analyzeWith(t, f, bad, nil)
	found := false
	for _, i := range p.Issues {
		found = found || strings.Contains(i.Message, "task 'weekly-report' names unknown acceptance agent 'ghost'")
	}
	if !found {
		t.Fatalf("issues = %+v", p.Issues)
	}
	good := strings.Replace(tasksBundle, `prompt: "Write the weekly report",`, `prompt: "Write the weekly report", acceptance: {agent: triage, repairs: 1},`, 1)
	if p := analyzeWith(t, f, good, nil); len(p.Issues) != 0 {
		t.Fatalf("issues = %+v", p.Issues)
	}
}

func TestTaskAcceptanceIsWrittenOnInstall(t *testing.T) {
	f := newDeployFixture(t)
	b := mustParse(t, strings.Replace(tasksBundle, `prompt: "Write the weekly report",`, `prompt: "Write the weekly report", acceptance: {agent: triage, repairs: 1},`, 1))
	if _, _, err := f.install(t, &b, nil); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range f.log.calls {
		if strings.HasPrefix(c, "task task-1 acceptance") {
			got = append(got, c)
		}
	}
	if want := []string{"task task-1 acceptance agent-2 repairs=1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("calls = %q", f.log.calls)
	}
}

const steppedBundle = `
name: ops
agents:
  - {key: writer, name: Writer, model: us-model}
tasks:
  - {key: report, name: Report, agent: writer, prompt: Join, steps: [facts, {task: draft, key: text, after: [facts]}]}
  - {key: facts, name: Facts, agent: writer, prompt: Find}
  - {key: draft, name: Draft, agent: writer, prompt: Write}
`

func TestATaskWithStepsInstallsAfterTheTasksItRuns(t *testing.T) {
	f := newDeployFixture(t)
	b := mustParse(t, steppedBundle)
	if p := analyzeWith(t, f, steppedBundle, nil); len(p.Issues) != 0 {
		t.Fatalf("issues = %+v", p.Issues)
	}
	_, res, err := f.install(t, &b, nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range f.log.calls {
		if strings.HasPrefix(c, "create task") {
			c = strings.Join(strings.Fields(c)[:4], " ")
		}
		if strings.Contains(c, "task") {
			got = append(got, c)
		}
	}
	want := []string{"create task task-1 Facts", "create task task-2 Draft", "create task task-3 Report",
		"task task-3 step facts runs task-1 after []", "task task-3 step text runs task-2 after [facts]"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("calls = %q", got)
	}
	f.log.calls = nil
	in := &bundleInstaller{w: f.w, approved: map[entityRef]bool{}}
	if _, err := in.install(context.Background(), &b, wirejson.Object{}, &priorInstall{bundle: b, result: res}, nil); err != nil || len(f.log.calls) != 0 {
		t.Fatalf("deploying the same bundle again: %q, %v", f.log.calls, err)
	}
}

const ownStepsBundle = `
name: ops
setup: [{key: city, label: City}]
agents:
  - {key: lead, name: Lead, model: us-model}
  - {key: scout, name: Scout, model: us-model}
  - {key: judge, name: Judge, model: us-model}
tasks:
  - key: report
    name: Report
    agent: lead
    prompt: Join
    steps:
      - {key: facts, agent: scout, prompt: "Find in ${setup.city}", parameters: {n: 1}, acceptance: {agent: judge, repairs: 1}}
      - {key: text, agent: scout, prompt: Write, after: [facts]}
`

func TestATaskWithStepsOfItsOwnInstalls(t *testing.T) {
	f := newDeployFixture(t)
	b := mustParse(t, ownStepsBundle)
	in := &bundleInstaller{w: f.w, approved: map[entityRef]bool{}}
	res, err := in.install(context.Background(), &b, wirejson.Object{{Key: "city", Value: "Oslo"}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range f.log.calls {
		if strings.HasPrefix(c, "task task-1 step") {
			got = append(got, c)
		}
	}
	want := []string{`task task-1 step facts asks agent-2 prompt="Find in Oslo" params=map[n:1] check=&{AgentID:agent-3 Repairs:1} after []`,
		`task task-1 step text asks agent-2 prompt="Write" params=map[] check=<nil> after [facts]`}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("calls = %q", f.log.calls)
	}

	raw, err := wirejson.Marshal(b.Tasks[0].dump(), wirejson.Compact)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := wirejson.Unmarshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	var c checker
	again, ok := bundleTaskFrom(&c, stored, nil)
	reread, err := wirejson.Marshal(again.dump(), wirejson.Compact)
	if !ok || err != nil || string(reread) != string(raw) {
		t.Fatalf("read back = %s, %v; stored %s", reread, err, raw)
	}
	renamed := (&priorInstall{bundle: b, result: res}).renamed(map[entityRef]string{{KindAgent, "ranger"}: "scout", {KindAgent, "critic"}: "judge"})
	if s := renamed.bundle.Tasks[0].Steps[0]; s.Agent != "ranger" || s.Acceptance.Agent != "critic" || s.Prompt == "" || b.Tasks[0].Steps[0].Agent != "scout" {
		t.Fatalf("renamed = %+v", s)
	}
}

func TestStepsOfATasksOwnAreChecked(t *testing.T) {
	f := newDeployFixture(t)
	for old, bad := range map[string][2]string{
		"agent: scout, prompt: Write": {"agent: ghost, prompt: Write", "task 'report' step 'text' references unknown agent 'ghost'"},
		"{agent: judge, repairs: 1}":  {"{agent: ghost}", "task 'report' step 'facts' names unknown acceptance agent 'ghost'"},
		"after: [facts]":              {"after: [ghost]", "step 'text' runs after 'ghost'"},
	} {
		if got := blockMessages(analyzeWith(t, f, strings.Replace(ownStepsBundle, old, bad[0], 1), nil)); len(got) != 1 || !strings.Contains(got[0], bad[1]) {
			t.Errorf("%s: blocks = %q", bad[0], got)
		}
	}
	for old, bad := range map[string]string{
		"key: text, agent: scout":     "agent: scout",
		"agent: scout, prompt: Write": "agent: scout",
		"prompt: Write":               "prompt: Write, task: report",
		"prompt: Write, after":        "prompt: ' ', after",
	} {
		if _, err := ParseBundle(strings.Replace(ownStepsBundle, old, bad, 1)); err == nil {
			t.Errorf("%s was accepted", bad)
		}
	}
}

func TestTaskStepsPlanRefusesAGraphThatCannotRun(t *testing.T) {
	f := newDeployFixture(t)
	for steps, want := range map[string]string{
		"[ghost]":  "task 'report' has unknown task 'ghost' as a step",
		"[report]": "task 'report' has task 'report' as a step, which has steps of its own",
		"[{task: facts, after: [draft]}, {task: draft, after: [facts]}]": "task 'report': steps wait for each other: facts -> draft -> facts",
	} {
		p := analyzeWith(t, f, strings.Replace(steppedBundle, "[facts, {task: draft, key: text, after: [facts]}]", steps, 1), nil)
		if got := blockMessages(p); len(got) != 1 || !strings.Contains(got[0], want) {
			t.Errorf("%s: blocks = %q", steps, got)
		}
	}
	for _, steps := range []string{"facts", "[{key: a}]", "[{task: facts, when: x}]", "[{task: facts, after: draft}]"} {
		if _, err := ParseBundle(strings.Replace(steppedBundle, "[facts, {task: draft, key: text, after: [facts]}]", steps, 1)); err == nil {
			t.Errorf("steps: %s was accepted", steps)
		}
	}
}

func TestTaskStepsFromAFolder(t *testing.T) {
	b, _, err := LoadBundleFolder(StrPairs{
		{EntryFile, "schema_version: 2\nname: ops\nagents:\n  include: agents/*.md\ntasks:\n  include: tasks/*.md\n"},
		{"agents/writer.md", "---\nname: writer\nmodel: m\n---\nWrite."},
		{"tasks/facts.md", "---\nname: facts\nagent: writer\n---\nFind\n"},
		{"tasks/report.md", "---\nname: report\nagent: writer\nsteps:\n  - facts\n  - task: facts\n    key: again\n    after: [facts]\n---\nJoin\n"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []BundleStep{{Key: "facts", Task: "facts"}, {Key: "again", Task: "facts", After: []string{"facts"}}}
	if got := b.Tasks[1].Steps; !reflect.DeepEqual(got, want) {
		t.Fatalf("steps = %+v", got)
	}
}

// A task that becomes one with steps while the task that had it as a step moves on is written
// after that one, whatever their order in the bundle.
func TestATaskGetsStepsOnlyOnceTheTaskThatRanItLetItGo(t *testing.T) {
	const v1 = `
name: ops
agents: [{key: w, name: W, model: us-model}]
tasks:
  - {key: a, name: A, agent: w, prompt: go}
  - {key: b, name: B, agent: w, prompt: go}
  - {key: report, name: Report, agent: w, prompt: go, steps: [a]}
`
	v2 := strings.NewReplacer("{key: a, name: A, agent: w, prompt: go}", "{key: a, name: A, agent: w, prompt: go, steps: [b]}", "steps: [a]", "steps: [b]").Replace(v1)
	f := newDeployFixture(t)
	b := mustParse(t, v1)
	_, res, err := f.install(t, &b, nil)
	if err != nil {
		t.Fatal(err)
	}
	prior := &priorInstall{bundle: b, result: res}
	next := mustParse(t, v2)
	f.log.calls = nil
	in := &bundleInstaller{w: f.w, approved: map[entityRef]bool{{KindTask, "a"}: true, {KindTask, "report"}: true}}
	if _, err := in.install(context.Background(), &next, wirejson.Object{}, prior, nil); err != nil {
		t.Fatal(err)
	}
	if got := f.log.calls; len(got) != 2 || !strings.Contains(got[0], "Report") || !strings.Contains(got[1], " A ") {
		t.Fatalf("calls = %q", got)
	}

	f.tasks.names["task-other"] = "Theirs"
	f.tasks.steps = map[string][]string{"task-1": nil, "task-other": {"task-1"}}
	p, err := (&bundleAnalyzer{existence: f.w, checks: f.w, prior: prior, shapes: fakeShapes{}, supplied: wirejson.Object{}}).analyze(context.Background(), &next)
	if err != nil {
		t.Fatal(err)
	}
	if got := blockMessages(p); len(got) != 1 || !strings.Contains(got[0], "saved task 'Theirs', which is not in this bundle, has it as a step") {
		t.Fatalf("blocks = %q", got)
	}
}
