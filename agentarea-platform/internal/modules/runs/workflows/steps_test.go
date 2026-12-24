package workflows

import (
	"slices"
	"strings"
	"testing"
	"time"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/testsuite"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
)

func stepTask(key string) string { return "step-task-" + key }

func step(key string, after ...string) api.TaskStep {
	return api.TaskStep{Key: key, Name: "Task " + key, DefinitionID: "def-" + key, AgentID: "agent-" + key, AgentName: "Agent " + key,
		Ask: "Do " + key, After: after}
}

// fork is one step and two at once after it.
func fork() []api.TaskStep {
	return []api.TaskStep{step("first"), step("left", "first"), step("right", "first")}
}

const forkResult = "### left: Task left\n\nleft done\n\n### right: Task right\n\nright done"

// steppedRun is a task with steps, each answering "<key> done"; its agent, once asked, "All together.".
func steppedRun(t *testing.T, steps ...api.TaskStep) (*fakeRun, AgentRunRequest) {
	t.Helper()
	f := newFakeRun()
	for _, s := range steps {
		f.llm[stepTask(s.Key)] = turns(calls(complete("c-"+s.Key, s.Key+" done")))
	}
	f.llm[parentTask] = turns(calls(complete("c1", "All together.")))
	meta, err := api.StepsMetadata(steps)
	if err != nil {
		t.Fatal(err)
	}
	req := request(nil)
	req.WorkflowMetadata = map[string]any{api.StepsMetadataKey: meta}
	return f, req
}

func (f *fakeRun) createdSteps() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, c := range f.created {
		if c.Step != nil {
			out = append(out, c.Step.Key)
		}
	}
	return out
}

func (f *fakeRun) createdStep(t *testing.T, key string) CreateDelegationTaskRequest {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.created {
		if c.Step != nil && c.Step.Key == key {
			return c
		}
	}
	t.Fatalf("step %s was not created", key)
	return CreateDelegationTaskRequest{}
}

func (f *fakeRun) userText(task string) string {
	var out []string
	for _, m := range f.messages(task, "user") {
		out = append(out, m.Content)
	}
	return strings.Join(out, "\n---\n")
}

func TestStepsRunInOrderAtOnceWhereTheyCanAndTheLastGiveTheResult(t *testing.T) {
	f, req := steppedRun(t, fork()...)
	f.deliver = map[string][]DeliveredFile{stepTask("left"): {{Path: "outputs/left.md"}}}
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)

	res := result(t, env)
	if !res.Success || res.FinalResponse != forkResult || f.llmCalls[parentTask] != 0 {
		t.Fatalf("result = %+v, the task's agent was called %d times", res, f.llmCalls[parentTask])
	}
	got := f.createdSteps()
	if len(got) != 3 || got[0] != "first" || !slices.Contains(got, "left") || !slices.Contains(got, "right") {
		t.Fatalf("steps = %v", got)
	}
	var order []string
	for _, r := range f.rows[parentTask] {
		if key, _ := r.Meta["step"].(string); key != "" {
			order = append(order, r.Name+" "+key)
		}
	}
	at := func(e string) int { return slices.Index(order, e) }
	if len(order) != 6 || at("delegation.started right") > at("delegation.completed left") || at("delegation.started left") > at("delegation.completed right") ||
		at("delegation.completed first") > at("delegation.started left") {
		t.Fatalf("left and right did not run at once after first: %v", order)
	}
	left := f.createdStep(t, "left")
	if left.TargetAgentID != "agent-left" || !strings.HasPrefix(left.Message, "Do left") || !strings.Contains(left.Message, "Find the answer") ||
		!strings.Contains(left.Message, "first done") {
		t.Fatalf("left was asked %+v", left)
	}
	if strings.Contains(f.createdStep(t, "first").Message, "Results of the steps") {
		t.Fatal("the first step has no steps before it")
	}
	said := f.userText(parentTask)
	for _, want := range []string{"Find the answer", "first done", "left done", "right done", "outputs/left.md"} {
		if !strings.Contains(said, want) {
			t.Fatalf("the conversation does not hold %q: %s", want, said)
		}
	}
	if !slices.ContainsFunc(f.statuses[parentTask], func(st TaskStatus) bool {
		return st.Status == StatusCompleted && st.Response == forkResult && slices.Equal(st.Artifacts, []string{"outputs/left.md"})
	}) {
		t.Fatalf("statuses = %+v", f.statuses[parentTask])
	}
	if st := f.lastStatus(parentTask); st.Steps == nil || !st.Steps.Complete || len(st.Steps.Done) != 0 {
		t.Fatalf("stored steps = %+v", st.Steps)
	}
	if res.TotalCost.String() != "0.03" {
		t.Fatalf("the steps' spend is not the task's: %s", res.TotalCost)
	}
}

func TestEachStepGetsAnEqualShareOfWhatIsLeft(t *testing.T) {
	for checked, want := range map[bool]map[string]string{
		false: {"first": "3.333333333333333333333333333", "left": "4.995", "right": "4.995"},
		true:  {"first": "2.5", "left": "3.33", "right": "3.33"},
	} {
		f, req := steppedRun(t, fork()...)
		if checked {
			req.WorkflowMetadata[acceptanceKey] = api.Acceptance{AgentID: "agent-9"}.Metadata()
			f.llm[childTask] = turns(text(`{"pass": true, "notes": ""}`))
		}
		env := newEnv(t, f)
		env.ExecuteWorkflow(AgentExecutionWorkflow, req)

		result(t, env)
		for key, share := range want {
			if got := f.createdStep(t, key).RunBudget; got == nil || got.String() != share {
				t.Errorf("checked %v: %s got %v, want %s", checked, key, got, share)
			}
		}
	}
}

func TestAFailedStepEndsTheTaskAndNothingAfterItStarts(t *testing.T) {
	f, req := steppedRun(t, fork()...)
	f.refuse = map[string]string{"left": "agent agent-left is archived"}
	req.WorkflowMetadata[api.StepsMetadataKey], _ = api.StepsMetadata(append(fork(), step("last", "left", "right")))
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)

	res := result(t, env)
	if res.Success || res.Status != StatusFailed || res.FailureReason != ReasonStepFailed || !strings.Contains(res.ErrorMessage, "Step 'left'") ||
		!strings.Contains(res.ErrorMessage, "is archived") {
		t.Fatalf("result = %+v", res)
	}
	if slices.Contains(f.createdSteps(), "last") || f.llmCalls[parentTask] != 0 {
		t.Fatalf("steps %v, the task's agent was called %d times", f.createdSteps(), f.llmCalls[parentTask])
	}
	st := f.lastStatus(parentTask)
	if st.Status != StatusFailed || st.Steps == nil || st.Steps.Complete || st.Steps.Done["first"].Result != "first done" || st.Steps.Done["right"].Result != "right done" {
		t.Fatalf("stored = %+v %+v", st, st.Steps)
	}
	if _, ok := st.Steps.Done["left"]; ok {
		t.Fatal("the failed step is stored as done")
	}
	if said := f.userText(parentTask); !strings.Contains(said, "Find the answer") || !strings.Contains(said, "Not finished: left, last.") {
		t.Fatalf("the conversation does not say how far the steps got: %s", said)
	}
}

func TestStepsWithoutRoomWaitForTheOnesThatRun(t *testing.T) {
	keys := []string{"a", "b", "c", "d", "e"}
	var steps []api.TaskStep
	for _, k := range keys {
		steps = append(steps, step(k))
	}
	for room := 1; room <= 3; room++ {
		f, req := steppedRun(t, steps...)
		f.room = room
		env := newEnv(t, f)
		env.ExecuteWorkflow(AgentExecutionWorkflow, req)
		if res := result(t, env); !res.Success || strings.Count(res.FinalResponse, " done") != len(keys) {
			t.Fatalf("room for %d: %+v", room, res)
		}
		if len(f.opened) != len(keys) {
			t.Fatalf("room for %d: ran %v", room, f.opened)
		}
	}
}

func TestAStepNothingCanMakeRoomForFailsTheTask(t *testing.T) {
	f, req := steppedRun(t, step("a"), step("b"))
	f.room, f.opened = 1, []string{"another task of the workspace"}
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)
	if res := result(t, env); res.Success || res.FailureReason != ReasonStepFailed || !strings.Contains(res.ErrorMessage, "3 tasks already run") {
		t.Fatalf("result = %+v", res)
	}
	if got := len(f.createdSteps()); got != 2 {
		t.Fatalf("asked %d times", got)
	}
}

func TestStepsThatWaitForEachOtherFailTheTask(t *testing.T) {
	f, req := steppedRun(t, step("a"), step("b", "c"), step("c", "b"))
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)
	if res := result(t, env); res.Success || res.FailureReason != ReasonStepFailed || f.llmCalls[parentTask] != 0 {
		t.Fatalf("result = %+v", res)
	}
}

// stoppedAt is the request that goes on with a task whose steps stopped once done had finished.
func stoppedAt(req AgentRunRequest, resume RunResume, done ...string) AgentRunRequest {
	out := map[string]any{}
	for _, k := range done {
		out[k] = map[string]any{"result": k + " done earlier", "task_id": stepTask(k)}
	}
	req.WorkflowMetadata[domain.StepsStateMetadataKey] = map[string]any{"complete": false, "done": out}
	resume.Snapshot, resume.SystemPromptMissing = ResumeSnapshot{NextSeq: 9, CurrentIteration: 1}, true
	req.Resume = &resume
	return req
}

func TestARetryRunsOnlyTheStepsThatAreLeft(t *testing.T) {
	f, req := steppedRun(t, fork()...)
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, stoppedAt(req, RunResume{Retry: true}, "first", "right"))

	if res := result(t, env); !res.Success || res.FinalResponse != "### left: Task left\n\nleft done\n\n### right: Task right\n\nright done earlier" {
		t.Fatalf("result = %+v", res)
	}
	if got := f.createdSteps(); !slices.Equal(got, []string{"left"}) {
		t.Fatalf("steps = %v", got)
	}
	if said := f.userText(parentTask); !strings.Contains(said, "right done earlier") || !strings.Contains(said, "left done") {
		t.Fatalf("the agent was told %s", said)
	}
}

func TestARetryAfterTheStepsAreOverDoesNotRunThemAgain(t *testing.T) {
	f, req := steppedRun(t, fork()...)
	req.WorkflowMetadata[domain.StepsStateMetadataKey] = map[string]any{"complete": true, "done": map[string]any{}}
	req.Resume = &RunResume{Retry: true, Snapshot: ResumeSnapshot{NextSeq: 9, CurrentIteration: 1}}
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)

	if res := result(t, env); !res.Success || len(f.created) != 0 {
		t.Fatalf("result = %+v, created %v", res, f.createdSteps())
	}
}

func say(env *testsuite.TestWorkflowEnvironment, message string) {
	env.SignalWorkflow(api.SignalWorkflowCommand, api.WorkflowCommandSignal{Command: api.CommandQueueMessage,
		Payload: map[string]any{"message": message, "sender": map[string]any{"type": "user", "id": "u-1"}}})
}

func TestAMessageAfterTheStepsGoesToTheTasksAgent(t *testing.T) {
	f, req := steppedRun(t, fork()...)
	req.TaskParameters = nil
	env := newEnv(t, f)
	env.RegisterDelayedCallback(func() {
		if st := f.lastStatus(parentTask); st.Status != StatusCompleted || st.Response != forkResult || f.llmCalls[parentTask] != 0 {
			t.Errorf("the steps are done, the task is %+v", st)
		}
		say(env, "Shorter, please")
	}, 10*time.Minute)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)

	if res := result(t, env); !res.Success || res.FinalResponse != "All together." || len(f.created) != 3 {
		t.Fatalf("result = %+v, steps %v", res, f.createdSteps())
	}
	said := f.userText(parentTask)
	if strings.Count(said, "Find the answer") != 1 || strings.Count(said, "left done") != 1 || !strings.HasSuffix(said, "Shorter, please") {
		t.Fatalf("the agent was told %s", said)
	}
	if got := f.messages(parentTask, "system"); len(got) != 1 {
		t.Fatalf("%d system prompts", len(got))
	}
}

func TestTheTasksAgentAnswersWhatWasWrittenWhileTheStepsRan(t *testing.T) {
	for _, checked := range []bool{false, true} {
		f, req := steppedRun(t, step("first"), step("next", "first"))
		f.llm[stepTask("first")] = turns(calls(ToolCall{ID: "w", Name: domain.ToolWait, Arguments: `{"seconds": 600, "reason": "render"}`}), calls(complete("c", "first done")))
		if checked {
			req.WorkflowMetadata[acceptanceKey] = api.Acceptance{AgentID: "agent-9"}.Metadata()
			f.llm[childTask] = turns(text(`{"pass": true, "notes": ""}`))
		}
		env := newEnv(t, f)
		env.RegisterDelayedCallback(func() { say(env, "Write it in French") }, time.Minute)
		env.ExecuteWorkflow(AgentExecutionWorkflow, req)

		if res := result(t, env); !res.Success || res.FinalResponse != "All together." || f.llmCalls[parentTask] != 1 {
			t.Fatalf("checked %v: result = %+v, the task's agent was called %d times", checked, res, f.llmCalls[parentTask])
		}
		if checks := len(f.created) - 2; checks != map[bool]int{true: 1}[checked] {
			t.Fatalf("checked %v: %d checks", checked, checks)
		}
		if said := f.userText(parentTask); !strings.HasSuffix(said, "Write it in French") || !strings.Contains(said, "next done") {
			t.Fatalf("checked %v: the agent was told %s", checked, said)
		}
	}
}

func TestTheTasksAgentRevisesAResultItsCheckSentBack(t *testing.T) {
	for name, c := range map[string]struct {
		verdicts []LLMCallResult
		repairs  int
		result   string
		blocked  bool
	}{
		"accepted":       {[]LLMCallResult{text(`{"pass": true, "notes": ""}`)}, 1, forkResult, false},
		"sent back once": {[]LLMCallResult{text(`{"pass": false, "notes": "Too long."}`), text(`{"pass": true, "notes": ""}`)}, 1, "All together.", false},
		"not to be sent": {[]LLMCallResult{text(`{"pass": false, "notes": "Too long."}`)}, 0, forkResult, true},
	} {
		f, req := steppedRun(t, fork()...)
		req.WorkflowMetadata[acceptanceKey] = api.Acceptance{AgentID: "agent-9", Repairs: c.repairs}.Metadata()
		f.llm[childTask] = turns(c.verdicts...)
		env := newEnv(t, f)
		env.ExecuteWorkflow(AgentExecutionWorkflow, req)

		res := result(t, env)
		if res.FinalResponse != c.result || res.Success == c.blocked || (res.Status == StatusBlocked) != c.blocked {
			t.Fatalf("%s: result = %+v", name, res)
		}
		if asked := f.llmCalls[parentTask] > 0; asked != (c.result == "All together.") {
			t.Fatalf("%s: the task's agent was called %d times", name, f.llmCalls[parentTask])
		}
		if said := f.userText(parentTask); !strings.Contains(said, "left done") || strings.Contains(said, "Too long.") != (name != "accepted") {
			t.Fatalf("%s: the conversation is %s", name, said)
		}
	}
}

// The check never gave a verdict on what the steps gave, so a retry checks that, and no agent redoes it.
func TestARetryAfterTheCheckBrokeChecksAgain(t *testing.T) {
	f, req := steppedRun(t, fork()...)
	req.WorkflowMetadata[acceptanceKey] = api.Acceptance{AgentID: "agent-9"}.Metadata()
	f.llm[childTask] = turns(text(`{"pass": true, "notes": ""}`))
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, stoppedAt(req, RunResume{Retry: true}, "first", "left", "right"))

	if res := result(t, env); !res.Success || len(f.created) != 1 || !f.created[0].Acceptance || f.llmCalls[parentTask] != 0 {
		t.Fatalf("result = %+v, created %+v", res, f.created)
	}
}

func TestAMessageIntoAStoppedTaskGoesToItsAgentNotToTheSteps(t *testing.T) {
	f, req := steppedRun(t, fork()...)
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, stoppedAt(req, RunResume{Message: "Write it without them"}, "first"))

	if res := result(t, env); !res.Success || len(f.created) != 0 {
		t.Fatalf("result = %+v, created %v", res, f.createdSteps())
	}
	if st := f.lastStatus(parentTask); st.Steps == nil || !st.Steps.Complete {
		t.Fatalf("a later retry would run the steps again: %+v", st.Steps)
	}
}

func TestAStepsResultIsCheckedBeforeTheStepsAfterItStart(t *testing.T) {
	checked := step("first")
	checked.Acceptance = &api.Acceptance{AgentID: "agent-9", Repairs: 1}
	f, req := steppedRun(t, checked, step("next", "first"))
	f.llm[stepTask("first")] = turns(calls(complete("c1", "draft")), calls(complete("c2", "final")))
	f.llm[childTask] = turns(text(`{"pass": false, "notes": "Too short."}`), text(`{"pass": true, "notes": ""}`))
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)

	if res := result(t, env); !res.Success {
		t.Fatalf("result = %+v", res)
	}
	var kinds []string
	for _, c := range f.created {
		if c.Acceptance {
			kinds = append(kinds, "check")
		} else {
			kinds = append(kinds, c.Step.Key)
		}
	}
	if !slices.Equal(kinds, []string{"first", "check", "check", "next"}) {
		t.Fatalf("subtasks = %v", kinds)
	}
	if m := f.createdStep(t, "next").Message; !strings.Contains(m, "final") || strings.Contains(m, "draft") {
		t.Fatalf("next was told %s", m)
	}
}

func TestAStepRunsWithItsOwnParameters(t *testing.T) {
	s := step("only")
	s.Parameters = map[string]any{api.ParamConnections: []any{map[string]any{"id": "conn-1", "allowed_tools": []any{"list"}}}, api.ParamModelOverride: "model-9", "topic": "x"}
	f, req := steppedRun(t, s)
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)

	result(t, env)
	for _, r := range f.resolves {
		own := r.TaskID == stepTask("only")
		if own != slices.Equal(r.Selections.ConnectionTools["conn-1"], []string{"list"}) || own != slices.Equal(r.Selections.ConnectionIDs, []string{"conn-1"}) || own != (r.Selections.ModelOverride == "model-9") {
			t.Fatalf("%s resolved %+v", r.TaskID, r.Selections)
		}
	}
}

func TestAStepWorksInTheTasksProjectWithItsAttachments(t *testing.T) {
	f, req := steppedRun(t, step("first"))
	req.WorkflowMetadata["project_id"] = "p-1"
	req.WorkflowMetadata["workspace_attachments"] = []any{map[string]any{"relative_path": "inputs/attachments/brief.pdf", "filename": "brief.pdf", "size": 3}}
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)
	if res := result(t, env); !res.Success {
		t.Fatalf("result = %+v", res)
	}
	system := f.messages(stepTask("first"), "system")
	if len(system) == 0 || !strings.Contains(system[0].Content, "inputs/attachments/brief.pdf") || !strings.Contains(system[0].Content, "Project input files") {
		t.Fatalf("the step's agent was told %+v", system)
	}
	i := slices.IndexFunc(f.resolves, func(r ResolveRunConfigRequest) bool { return r.TaskID == stepTask("first") })
	if i < 0 || f.resolves[i].Selections.ProjectID != "p-1" {
		t.Fatalf("the step's configuration was asked with %+v", f.resolves)
	}
}

func TestStoppingTheTaskStopsItsRunningSteps(t *testing.T) {
	f, req := steppedRun(t, step("first"), step("slow", "first"), step("never", "slow"))
	f.llm[stepTask("slow")] = turns(calls(ToolCall{ID: "w", Name: domain.ToolWait, Arguments: `{"seconds": 3600, "reason": "render"}`}), calls(complete("c", "late")))
	env := newEnv(t, f)
	env.RegisterDelayedCallback(env.CancelWorkflow, 10*time.Minute)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)

	if !env.IsWorkflowCompleted() || env.GetWorkflowError() == nil {
		t.Fatal("the task was not stopped")
	}
	if got := f.createdSteps(); !slices.Equal(got, []string{"first", "slow"}) {
		t.Fatalf("steps = %v", got)
	}
	if st := f.lastStatus(parentTask); st.Status != StatusCancelled || st.Steps == nil || st.Steps.Complete || len(st.Steps.Done) != 1 {
		t.Fatalf("stored = %+v %+v", st, st.Steps)
	}
	if st := f.lastStatus(stepTask("slow")); st.Status != StatusCancelled {
		t.Fatalf("the running step ended %+v", st)
	}
}

func TestAPausedTaskStartsNoStepUntilItIsResumed(t *testing.T) {
	f, req := steppedRun(t, step("first"), step("next", "first"))
	f.llm[stepTask("first")] = turns(calls(ToolCall{ID: "w", Name: domain.ToolWait, Arguments: `{"seconds": 600, "reason": "render"}`}), calls(complete("c", "first done")))
	env := newEnv(t, f)
	env.RegisterDelayedCallback(func() { env.SignalWorkflow(api.SignalPause, api.PauseSignal{}) }, time.Minute)
	env.RegisterDelayedCallback(func() {
		if got := f.createdSteps(); !slices.Equal(got, []string{"first"}) {
			t.Errorf("a paused task started %v", got)
		}
		env.SignalWorkflow(api.SignalResume, api.PauseSignal{})
	}, time.Hour)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)

	if res := result(t, env); !res.Success || len(f.createdSteps()) != 2 {
		t.Fatalf("result = %+v, steps %v", res, f.createdSteps())
	}
}

func runnerEnv(t *testing.T, f *fakeRun, req AgentRunRequest) (*testsuite.TestWorkflowEnvironment, *fakeRunner) {
	t.Helper()
	req.WorkflowMetadata[runnerClientKey] = "client-1" // pragma: allowlist secret
	runner := &fakeRunner{reply: func(int) (RunnerTurnResult, error) {
		return RunnerTurnResult{Status: "completed", Response: "All together."}, nil
	}}
	env := newEnv(t, f)
	env.RegisterActivityWithOptions(runner.run, activity.RegisterOptions{Name: api.ActivityRunRunnerTurn})
	env.RegisterActivityWithOptions(runner.deliver, activity.RegisterOptions{Name: api.ActivityDeliverToRunner})
	return env, runner
}

func TestAnAgentOnARunnerIsToldTheTaskAndItsStepsResultsOnceItIsAsked(t *testing.T) {
	for _, retry := range []bool{false, true} {
		for _, ask := range []string{"", "a message", "the check"} {
			f, req := steppedRun(t, step("first"), step("next", "first"))
			last := "next done"
			switch ask {
			case "a message":
				req.TaskParameters = nil
				last = "Shorter, please"
			case "the check":
				req.WorkflowMetadata[acceptanceKey] = api.Acceptance{AgentID: "agent-9", Repairs: 1}.Metadata()
				f.llm[childTask] = turns(text(`{"pass": false, "notes": "Too long."}`), text(`{"pass": true, "notes": ""}`))
				last = "Too long."
			}
			if retry {
				req = stoppedAt(req, RunResume{Retry: true}, "first")
			}
			env, runner := runnerEnv(t, f, req)
			if ask == "a message" {
				env.RegisterDelayedCallback(func() { say(env, last) }, 10*time.Minute)
			}
			env.ExecuteWorkflow(AgentExecutionWorkflow, req)

			res := result(t, env)
			said := f.userText(parentTask)
			if ask == "" {
				if !res.Success || res.FinalResponse != "next done" || len(runner.turns) != 0 || !strings.Contains(said, "next done") {
					t.Fatalf("retry %v: result = %+v, turns %d, conversation %s", retry, res, len(runner.turns), said)
				}
				continue
			}
			if !res.Success || res.FinalResponse != "All together." || len(runner.turns) != 1 {
				t.Fatalf("retry %v, %s: result = %+v, turns %d", retry, ask, res, len(runner.turns))
			}
			m, at := runner.turns[0].Message, 0
			for _, want := range []string{"Find the answer", "first done", "next done", last} {
				i := strings.Index(m[at:], want)
				if i < 0 {
					t.Fatalf("retry %v, %s: the runner was told %q, lacks %q in order", retry, ask, m, want)
				}
				at += i
			}
			if st := f.lastStatus(parentTask); !strings.Contains(st.Steps.Ask, last) || strings.Contains(st.Steps.Ask, "first done") {
				t.Fatalf("retry %v, %s: a retry would ask %q", retry, ask, st.Steps.Ask)
			}
			if strings.Count(m, "Find the answer") != 1 {
				t.Fatalf("retry %v, %s: the runner was told the task twice: %s", retry, ask, m)
			}
		}
	}
}

// A runner is sent one message a turn and never the conversation, so a task that goes on before
// its CLI has a session starts it from the task and the steps' results again.
func TestARunnerWithoutASessionIsToldTheStepsResultsAgain(t *testing.T) {
	both := map[string]any{"first": map[string]any{"result": "first done"}, "next": map[string]any{"result": "next done"}}
	for name, c := range map[string]struct {
		state   map[string]any
		session string
		resume  RunResume
		want    []string
		not     string
	}{
		"a retry of its first turn": {state: map[string]any{"complete": true, "done": both}, resume: RunResume{Retry: true},
			want: []string{"Find the answer", "first done", "next done"}},
		"a message after a failed step": {state: map[string]any{"complete": false, "done": map[string]any{"first": both["first"]}},
			resume: RunResume{Message: "Go on without it"}, want: []string{"Find the answer", "Not finished: next.", "first done", "Go on without it"}},
		"a retry of what it was asked": {state: map[string]any{"complete": true, "done": both, "ask": "Shorter, please"}, resume: RunResume{Retry: true},
			want: []string{"Find the answer", "next done", "Shorter, please"}},
		"a message after its check": {state: map[string]any{"complete": true, "done": both, "ask": "Too long."}, resume: RunResume{Message: "Go on"},
			want: []string{"Find the answer", "next done", "Too long.", "Go on"}},
		"a message into its session": {state: map[string]any{"complete": true, "done": both}, session: "sess-1",
			resume: RunResume{Message: "Shorter, please"}, want: []string{"Shorter, please"}, not: "first done"},
	} {
		f, req := steppedRun(t, step("first"), step("next", "first"))
		req.WorkflowMetadata[domain.StepsStateMetadataKey] = c.state
		if c.session != "" {
			req.WorkflowMetadata[runnerSessionKey] = c.session
		}
		c.resume.Snapshot = ResumeSnapshot{NextSeq: 9, CurrentIteration: 1}
		req.Resume = &c.resume
		env, runner := runnerEnv(t, f, req)
		env.ExecuteWorkflow(AgentExecutionWorkflow, req)

		if res := result(t, env); !res.Success || len(runner.turns) != 1 || len(f.created) != 0 {
			t.Fatalf("%s: result = %+v, turns %d, steps %v", name, res, len(runner.turns), f.createdSteps())
		}
		m, at := runner.turns[0].Message, 0
		for _, want := range c.want {
			i := strings.Index(m[at:], want)
			if i < 0 {
				t.Fatalf("%s: the runner was told %q, lacks %q in order", name, m, want)
			}
			at += i
		}
		if strings.Count(m, "Find the answer") > 1 || (c.not != "" && strings.Contains(m, c.not)) {
			t.Fatalf("%s: the runner was told %q", name, m)
		}
		if st := f.lastStatus(parentTask); st.Steps == nil || !st.Steps.Complete || len(st.Steps.Done) == 0 {
			t.Fatalf("%s: another retry would have no results to tell: %+v", name, st.Steps)
		}
	}
}

func TestStepsDoNotTravelWithToolCallsAndTheirProgressIsStoredAsTheyFinish(t *testing.T) {
	f, req := steppedRun(t, step("first"), step("next", "first"))
	f.llm[parentTask] = turns(calls(ToolCall{ID: "s", Name: "search", Arguments: `{"q": "x"}`}), calls(complete("c1", "done")))
	req.TaskParameters = nil
	env := newEnv(t, f)
	env.RegisterDelayedCallback(func() { say(env, "Look it up") }, 10*time.Minute)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)

	if res := result(t, env); !res.Success || len(f.toolCalls) != 1 {
		t.Fatalf("result = %+v, tool calls %d", res, len(f.toolCalls))
	}
	if _, ok := f.toolCalls[0].RunMetadata[api.StepsMetadataKey]; ok {
		t.Fatal("a tool call carries the steps")
	}
	st := f.statuses[parentTask][0]
	if st.Status != "running" || st.Steps == nil || st.Steps.Complete || st.Steps.Done["first"].Result != "first done" {
		t.Fatalf("stored once the first step finished: %+v %+v", st, st.Steps)
	}
}
