package harness

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestAnACPTurnStreamsItsMessageAndSaysItOnceWhole(t *testing.T) {
	stream := newACPStream("turn")
	sameJSON(t, acpEvents(decoded(t, `{"sessionUpdate":"agent_message_chunk","messageId":"m1","content":{"type":"text","text":"Hel"}}`), stream),
		`[{"kind":"message.delta","item_id":"m1","text":"Hel"}]`)
	acpEvents(decoded(t, `{"sessionUpdate":"agent_message_chunk","messageId":"m1","content":{"type":"text","text":"lo"}}`), stream)
	sameJSON(t, acpEvents(decoded(t, `{"sessionUpdate":"tool_call","toolCallId":"c1","title":"Read config","status":"pending",
		"rawInput":{"path":"a.toml"}}`), stream),
		`[{"kind":"message","item_id":"m1","text":"Hello"},{"kind":"tool.call","id":"c1","name":"Read config","arguments":{"path":"a.toml"}}]`)
	sameJSON(t, acpEvents(decoded(t, `{"sessionUpdate":"tool_call_update","toolCallId":"c1","status":"completed",
		"content":[{"type":"content","content":{"type":"text","text":"x = 1"}}]}`), stream),
		`[{"kind":"tool.result","id":"c1","name":"Read config","output":"x = 1","success":true}]`)
	if stream.response() != "Hello" {
		t.Fatalf("response %q", stream.response())
	}
}

func TestASessionsModelsAreItsModelOptionsValues(t *testing.T) {
	options := list(decoded(t, `{"o":[{"id":"mode","category":"mode","options":[{"value":"ask"}]},
		{"id":"model","category":"model","currentValue":"opencode/a-free","options":[{"value":"opencode/a-free"},{"value":"openrouter/b"}]}]}`)["o"])
	if acpModelOption(options) != "model" {
		t.Fatalf("model option %q", acpModelOption(options))
	}
	if got := acpModels(options); !slices.Equal(got, []string{"opencode/a-free", "openrouter/b"}) {
		t.Fatalf("models %v", got)
	}
	if acpModelOption(nil) != "" {
		t.Fatal("no options have a model option")
	}
}

func TestAPermissionIsAnsweredWithTheAllowOnceOrRejectOnceOption(t *testing.T) {
	options := list(decoded(t, `{"o":[{"optionId":"yes-always","kind":"allow_always"},{"optionId":"yes","kind":"allow_once"},
		{"optionId":"no","kind":"reject_once"}]}`)["o"])
	if acpPermissionOption(options, true) != "yes" || acpPermissionOption(options, false) != "no" {
		t.Fatal("not the once options")
	}
	if got := acpPermissionOption(list(decoded(t, `{"o":[{"optionId":"a","kind":"allow_always"}]}`)["o"]), true); got != "a" {
		t.Fatalf("got %q", got)
	}
}

func TestEachACPHarnessHasItsCommandAndACustomOneNeedsOneGiven(t *testing.T) {
	if got, err := acpCommand("opencode", nil); err != nil || !slices.Equal(got, []string{"opencode", "acp"}) {
		t.Fatalf("opencode: %v %v", got, err)
	}
	if got, err := acpCommand("acp", []string{"/opt/agent", "--acp"}); err != nil || !slices.Equal(got, []string{"/opt/agent", "--acp"}) {
		t.Fatalf("custom: %v %v", got, err)
	}
	if _, err := acpCommand("acp", nil); err == nil || !strings.Contains(err.Error(), "needs a command") {
		t.Fatalf("custom without a command: %v", err)
	}
	if !Known("goose") || !Known("acp") || !Known("codex") || Known("harness") {
		t.Fatal("Known")
	}
	if _, err := New(Config{API: mustURL(t, "http://127.0.0.1:1"), Root: t.TempDir(), Harnesses: []string{"acp"}}); err == nil {
		t.Fatal("a machine ran a custom acp harness without its command")
	}
	if _, err := New(Config{API: mustURL(t, "http://127.0.0.1:1"), Root: t.TempDir(), Harnesses: []string{"harness"}}); err == nil {
		t.Fatal("a machine ran an unknown harness")
	}
}

type finishedTurn struct {
	status string
	o      outcome
}

// recordingSink keeps what a turn reports.
type recordingSink struct {
	mu        sync.Mutex
	sessionID string
	events    []body
	asks      chan approvalAsk
	done      chan finishedTurn
}

func newRecordingSink() *recordingSink {
	return &recordingSink{asks: make(chan approvalAsk, 8), done: make(chan finishedTurn, 1)}
}

func (s *recordingSink) started(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessionID = id
}

func (s *recordingSink) event(b body) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, b)
}

func (s *recordingSink) approval(ask approvalAsk)      { s.asks <- ask }
func (s *recordingSink) steered(string, bool)          {}
func (s *recordingSink) finished(st string, o outcome) { s.done <- finishedTurn{st, o} }

func TestAnACPTurnRunsAPromptAsksAPersonAboutAPermissionAndEndsWithTheAnswer(t *testing.T) {
	root := t.TempDir()
	agent := fakeCLI(t, t.TempDir(), "agent", "acp")
	on := true
	a := &turnAssign{TurnID: "turn-1", TaskID: "task-1", AgentID: "agent-1", Iteration: 1, Message: "Hi",
		RequestedBy: "person", Sandbox: &on, Token: "t", MCPPath: "/mcp/clients/c1"}
	s := newRecordingSink()
	turn, err := startACPTurn(&Config{Root: root}, "http://127.0.0.1:9/relay/task-1", a, s, []string{agent}, quiet())
	if err != nil {
		t.Fatal(err)
	}
	var result finishedTurn
	select {
	case ask := <-s.asks:
		if ask.ItemID != "t1" || ask.ToolName != "Write file" {
			t.Fatalf("asked %+v", ask)
		}
		turn.decide(ask.RequestID, true)
		result = <-s.done
	case result = <-s.done:
		t.Fatalf("the turn ended without asking: %+v %v", result, deref(result.o.err))
	case <-time.After(10 * time.Second):
		t.Fatal("the turn asked nothing")
	}
	if result.status != statusCompleted || deref(result.o.response) != "Done" || result.o.sessionID != "s1" {
		t.Fatalf("finished %s %q %q %q", result.status, deref(result.o.response), result.o.sessionID, deref(result.o.err))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sessionID != "s1" {
		t.Fatalf("started %q", s.sessionID)
	}
	var approved, said bool
	for _, e := range s.events {
		approved = approved || (e["kind"] == "tool.result" && e["output"] == "ok" && e["success"] == true)
		said = said || (e["kind"] == "message" && e["text"] == "Hi")
	}
	if !approved || !said {
		t.Fatalf("events %v", s.events)
	}
	if _, err := os.Stat(filepath.Join(root, "tasks", "task-1")); err != nil {
		t.Fatalf("the turn ran outside its task folder: %v", err)
	}
}

func TestAnACPHarnessReportsTheModelsItsSessionOffers(t *testing.T) {
	agent := fakeCLI(t, t.TempDir(), "agent", "acp")
	report, err := acpRunnerReport(context.Background(), &Config{Root: t.TempDir(), ACPCommand: []string{agent}}, "acp", quiet())
	if err != nil {
		t.Fatal(err)
	}
	sameJSON(t, report, `{"models":[{"name":"opencode/a-free","reasoning_levels":[],"default_reasoning":null},
		{"name":"openrouter/b","reasoning_levels":[],"default_reasoning":null}],"default_model":"opencode/a-free"}`)
}
