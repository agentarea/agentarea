package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/code"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
)

const (
	// parallelScripts is how many scripts a process computes at once, 128 MiB each at most.
	parallelScripts = 4
	// maxScriptAnswer and maxScriptAnswers bound one call's answer, and a script's all together.
	maxScriptAnswer  = 8 << 20
	maxScriptAnswers = domain.MaxCodeAnswerBytes
	// maxRoundCalls and maxRoundArgs bound the calls one round answers with, which the run's
	// history carries; the script gets the rest of a larger batch in the rounds after it.
	maxRoundCalls = 50
	maxRoundArgs  = 1 << 20
	// scriptAnswerPreview is how much of an answer a call's event shows.
	scriptAnswerPreview = 2000
	parallelReads       = 16
	scriptPart          = "script"
	keepAttempts        = 3
)

// ScriptStart is a script's first round: what the agent wrote and what it may call.
type ScriptStart struct {
	Source     string
	Namespaces []api.CodeNamespace
	Now        time.Time
}

// ScriptRefusal is a call of the script that has no kept answer: it was refused or did not run.
type ScriptRefusal struct {
	N           int
	Tool, Error string
}

// ScriptRound runs a script over the answers its first Settled calls have. Start is set
// on the first round only; the script is read back by its ID after it.
type ScriptRound struct {
	TaskID, FilesTaskID, Script string
	Start                       *ScriptStart
	Settled                     int
	Refused                     []ScriptRefusal
}

// ScriptResult is the calls the script waits for, or, without any, how it ended:
// Result is what the model reads.
type ScriptResult struct {
	Pending []code.Call
	Success bool
	Result  string
	Error   string
}

// answerScript keeps what a tool answered for the script that called it, whole, and
// leaves the run a preview.
func (s *Service) answerScript(ctx context.Context, p Principal, in ToolCall, res ToolResult) ToolResult {
	a := scriptAnswer(in.ToolName, res.Out)
	res.Out.StructuredContent, res.Out.StructuredContentDropped = nil, false
	if r := []rune(res.Out.Result); len(r) > scriptAnswerPreview {
		res.Out.Result = string(r[:scriptAnswerPreview]) + fmt.Sprintf("\n... [%d characters, all given to the script]", len(r))
	}
	body, err := json.Marshal(a)
	if err == nil {
		key := domain.CodeKey(p.WorkspaceID, in.TaskID, in.Script, strconv.Itoa(in.ScriptCall))
		// A failed activity would make the call again, so only the write is retried.
		for i := range keepAttempts {
			if err = s.putText(ctx, key, string(body), "application/json"); err == nil || i == keepAttempts-1 {
				break
			}
			select {
			case <-ctx.Done():
			case <-time.After(time.Duration(i+1) * 200 * time.Millisecond):
			}
		}
	}
	if err != nil {
		s.d.Log.ErrorContext(ctx, "a tool answer could not be kept for the script", "call", callRef(in), "error", err)
		if res.Out.Success {
			res.Out.Success, res.Out.Error = false, "the tool ran, but its answer was lost: "+err.Error()
		}
		return res
	}
	res.Kept, res.AnswerBytes = true, len(body)
	return res
}

// scriptAnswer is a tool's answer as a value: its structured content, its text as JSON
// when it is JSON, else its text. The files a tool returned are named in its text alone.
func scriptAnswer(tool string, out ToolOutput) code.Answer {
	fail := func(msg string) code.Answer { return code.Answer{Tool: tool, Error: &msg} }
	if !out.Success {
		return fail(firstNonBlank(out.Error, out.Result, "the tool failed"))
	}
	var value []byte
	if out.StructuredContent != nil && len(out.Files) == 0 && len(out.Images) == 0 {
		value, _ = json.Marshal(out.StructuredContent)
	}
	if value == nil && json.Valid([]byte(out.Result)) {
		value = []byte(out.Result)
	}
	if value == nil {
		value, _ = json.Marshal(out.Result)
	}
	if len(value) > maxScriptAnswer {
		return fail(fmt.Sprintf("the answer is %d MiB, more than the %d MiB a script can take; ask for less at once", len(value)>>20, maxScriptAnswer>>20))
	}
	return code.Answer{Tool: tool, Value: value}
}

func firstNonBlank(xs ...string) string {
	for _, x := range xs {
		if strings.TrimSpace(x) != "" {
			return x
		}
	}
	return ""
}

// RunScript runs one round of an agent's script. It calls no tool: the run makes the
// calls it answers with. What is wrong with the script is its result, not an error.
func (s *Service) RunScript(ctx context.Context, p Principal, in ScriptRound) (ScriptResult, error) {
	if _, err := workspace(p); err != nil {
		return ScriptResult{}, err
	}
	script, err := s.script(ctx, p, in)
	var bad *code.SourceError
	if errors.As(err, &bad) {
		return ScriptResult{Error: bad.Msg}, nil
	}
	if err != nil {
		return ScriptResult{}, err
	}
	out, err := s.d.Code.Run(ctx, script, in.Settled, func(ctx context.Context) ([]code.Answer, error) { return s.scriptAnswers(ctx, p, in) })
	switch {
	case errors.Is(err, errAnswersTooLarge):
		return ScriptResult{Error: scriptFailure(fmt.Sprintf("the answers its calls got take more than the %d MiB a script can hold; "+
			"split the job into several scripts", maxScriptAnswers>>20), nil, in.Settled)}, nil
	case errors.Is(err, code.ErrDiverged):
		return ScriptResult{}, nonRetryable("ScriptDiverged", err.Error(), err)
	case err != nil:
		return ScriptResult{}, err
	case len(out.Pending) > 0:
		return ScriptResult{Pending: firstCalls(out.Pending)}, nil
	case out.Error != "":
		return ScriptResult{Error: scriptFailure(out.Error, out.Logs, in.Settled)}, nil
	}
	return ScriptResult{Success: true, Result: s.scriptResult(ctx, p, in, out)}, nil
}

var errAnswersTooLarge = errors.New("the answers of the script are too large together")

// firstCalls are the calls of a batch the run makes now.
func firstCalls(calls []code.Call) []code.Call {
	size := 0
	for i, c := range calls {
		raw, _ := json.Marshal(c.Args)
		if size += len(raw); i > 0 && (i == maxRoundCalls || size > maxRoundArgs) {
			return calls[:i]
		}
	}
	return calls
}

func (s *Service) script(ctx context.Context, p Principal, in ScriptRound) (code.Script, error) {
	key := domain.CodeKey(p.WorkspaceID, in.TaskID, in.Script, scriptPart)
	if in.Start == nil {
		body, err := s.getText(ctx, key)
		if err != nil {
			return code.Script{}, fmt.Errorf("read the script %s: %w", in.Script, err)
		}
		var script code.Script
		return script, json.Unmarshal([]byte(body), &script)
	}
	js, err := s.d.Code.Compile(ctx, in.Start.Source)
	if err != nil {
		return code.Script{}, err
	}
	script := code.Script{JS: js, API: code.API{}, Now: in.Start.Now.UnixMilli()}
	for _, ns := range in.Start.Namespaces {
		methods := make(map[string]code.Method, len(ns.Tools))
		for _, t := range ns.Tools {
			methods[t.Method] = code.Method{Tool: t.Tool, Type: t.Type}
		}
		script.API[ns.Name] = methods
	}
	body, err := json.Marshal(script)
	if err != nil {
		return code.Script{}, err
	}
	if err := s.putText(ctx, key, string(body), "application/json"); err != nil {
		return code.Script{}, fmt.Errorf("keep the script %s: %w", in.Script, err)
	}
	return script, nil
}

// scriptAnswers are the answers of the script's settled calls, in call order.
func (s *Service) scriptAnswers(ctx context.Context, p Principal, in ScriptRound) ([]code.Answer, error) {
	answers := make([]code.Answer, in.Settled)
	refused := make(map[int]bool, len(in.Refused))
	for _, r := range in.Refused {
		if r.N < 0 || r.N >= in.Settled {
			return nil, nonRetryable("ValueError", fmt.Sprintf("refused call %d is not among the %d settled", r.N, in.Settled), nil)
		}
		refused[r.N] = true
		answers[r.N] = code.Answer{Tool: r.Tool, Error: &r.Error}
	}
	errs := make([]error, in.Settled)
	var size atomic.Int64
	slots := make(chan struct{}, parallelReads)
	var wg sync.WaitGroup
	for n := range in.Settled {
		if refused[n] {
			continue
		}
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			if size.Load() > maxScriptAnswers {
				errs[n] = errAnswersTooLarge
				return
			}
			body, err := s.getText(ctx, domain.CodeKey(p.WorkspaceID, in.TaskID, in.Script, strconv.Itoa(n)))
			size.Add(int64(len(body)))
			if err == nil {
				err = json.Unmarshal([]byte(body), &answers[n])
			}
			if err != nil {
				errs[n] = fmt.Errorf("read the answer to call %d of the script %s: %w", n, in.Script, err)
			}
		})
	}
	wg.Wait()
	if size.Load() > maxScriptAnswers {
		return nil, errAnswersTooLarge
	}
	return answers, errors.Join(errs...)
}

// scriptResult is a finished script as the model reads it: its log, then its value,
// which is a task file when the two are too long for the conversation.
func (s *Service) scriptResult(ctx context.Context, p Principal, in ScriptRound, out code.Outcome) string {
	value := out.Value
	var text string
	if json.Unmarshal([]byte(value), &text) == nil {
		value = text
	}
	log := strings.Join(out.Logs, "\n")
	switch {
	case out.Value == "" && log == "":
		return "(the script returned nothing and logged nothing)"
	case out.Value == "":
		return "Log:\n" + log + "\n\n(the script returned nothing)"
	}
	if len([]rune(value))+len([]rune(log)) > domain.OutputOffloadChars {
		value = s.keepScriptValue(ctx, p, in, value)
	}
	if log == "" {
		return value
	}
	return "Log:\n" + log + "\n\nReturned:\n" + value
}

func (s *Service) keepScriptValue(ctx context.Context, p Principal, in ScriptRound, value string) string {
	path, err := putToolOutput(ctx, s.d.Workspace, p, in.TaskID, in.FilesTaskID, outputID("script", in.Script), value)
	if err == nil {
		return domain.OutputSummary(value, path)
	}
	s.d.Log.WarnContext(ctx, "a script's result could not be kept as a file", "task_id", in.TaskID, "error", err)
	r := []rune(value)
	return fmt.Sprintf("%s\n... [cut: %d characters; keeping them as a file failed: %v]", string(r[:min(len(r), domain.OutputOffloadChars/2)]), len(r), err)
}

func scriptFailure(msg string, logs []string, made int) string {
	if made > 0 {
		msg += fmt.Sprintf("\n%d tool call(s) of the script were made and stay done; do not make a change again.", made)
	}
	if len(logs) > 0 {
		msg += "\nLog:\n" + strings.Join(logs, "\n")
	}
	return msg
}
