package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// acpStream is the messages and tool calls of one ACP turn, as its updates arrive.
type acpStream struct {
	prefix    string
	messageID string
	text      string
	count     int
	last      string
	toolNames map[string]string
}

func newACPStream(prefix string) *acpStream {
	return &acpStream{prefix: prefix, toolNames: map[string]string{}}
}

// response is what the agent said last, the turn's answer.
func (s *acpStream) response() string { return s.last }

// flush is the message under way, as one event, once something else begins.
func (s *acpStream) flush() []body {
	if s.messageID == "" || s.text == "" {
		s.messageID = ""
		return nil
	}
	done := body{"kind": "message", "item_id": s.messageID, "text": s.text}
	s.last, s.messageID, s.text = s.text, "", ""
	return []body{done}
}

func (s *acpStream) chunk(id, chunk string) []body {
	var out []body
	if s.messageID != "" && id != "" && id != s.messageID {
		out = s.flush()
	}
	if s.messageID == "" {
		s.messageID = id
		if id == "" {
			s.count++
			s.messageID = fmt.Sprintf("%s-m%d", s.prefix, s.count)
		}
	}
	s.text += chunk
	return append(out, body{"kind": "message.delta", "item_id": s.messageID, "text": chunk})
}

func (s *acpStream) nameTool(id, name string) string {
	s.toolNames[id] = name
	return name
}

func (s *acpStream) toolName(id string, fallback any) string {
	if n, ok := s.toolNames[id]; ok {
		return n
	}
	if fallback == nil {
		return "tool"
	}
	return text(fallback)
}

// acpToolOutput is the text of an ACP tool call's content blocks, or its raw output.
func acpToolOutput(update map[string]any) string {
	var parts []string
	for _, raw := range list(update["content"]) {
		block := obj(raw)
		part := ""
		switch {
		case block["type"] == "content" && obj(block["content"])["type"] == "text":
			part = text(obj(block["content"])["text"])
		case block["type"] == "diff":
			part = text(block["path"]) + "\n" + text(block["newText"])
		}
		if part != "" {
			parts = append(parts, part)
		}
	}
	if len(parts) > 0 {
		return strings.Join(parts, "\n")
	}
	if update["rawOutput"] == nil {
		return ""
	}
	b, err := json.Marshal(update["rawOutput"])
	if err != nil {
		return text(update["rawOutput"])
	}
	return string(b)
}

func firstOf(m map[string]any, keys ...string) any {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			return v
		}
	}
	return nil
}

// acpEvents is what an ACP `session/update` adds to the turn.
func acpEvents(update map[string]any, stream *acpStream) []body {
	switch update["sessionUpdate"] {
	case "agent_message_chunk":
		content := obj(update["content"])
		if t := text(content["text"]); content["type"] == "text" && t != "" {
			id, _ := update["messageId"].(string)
			return stream.chunk(id, t)
		}
	case "agent_thought_chunk":
		content := obj(update["content"])
		if t := text(content["text"]); content["type"] == "text" && t != "" {
			id := "thought"
			if m, ok := update["messageId"]; ok && m != nil {
				id = text(m)
			}
			return []body{{"kind": "message.delta", "item_id": id + "-thinking", "text": t, "channel": "thinking"}}
		}
	case "tool_call":
		id := text(update["toolCallId"])
		label := firstOf(update, "title", "name", "kind")
		if label == nil {
			label = "tool"
		}
		name := stream.nameTool(id, text(label))
		events := append(stream.flush(), body{"kind": "tool.call", "id": id, "name": name, "arguments": obj(update["rawInput"])})
		if update["status"] == "completed" || update["status"] == "failed" {
			events = append(events, body{"kind": "tool.result", "id": id, "name": name, "output": acpToolOutput(update),
				"success": update["status"] == "completed"})
		}
		return events
	case "tool_call_update":
		id := text(update["toolCallId"])
		name := stream.toolName(id, update["title"])
		output := acpToolOutput(update)
		if update["status"] == "completed" || update["status"] == "failed" {
			return []body{{"kind": "tool.result", "id": id, "name": name, "output": output, "success": update["status"] == "completed"}}
		}
		if output != "" {
			return []body{{"kind": "tool.progress", "id": id, "name": name, "output": output}}
		}
	}
	return nil
}

// acpModelOption is the id of a session's model option, the way OpenCode offers its models.
func acpModelOption(configOptions []any) string {
	for _, o := range configOptions {
		if option := obj(o); option["category"] == "model" {
			return text(option["id"])
		}
	}
	return ""
}

// acpModels are the models a session offers, by the value that picks one.
func acpModels(configOptions []any) []string {
	models := []string{}
	for _, o := range configOptions {
		if option := obj(o); option["category"] == "model" {
			for _, c := range list(option["options"]) {
				models = append(models, text(obj(c)["value"]))
			}
			return models
		}
	}
	return models
}

// acpPermissionOption is the option that answers a permission request: allow once, or reject once.
func acpPermissionOption(options []any, approved bool) string {
	wanted := []string{"reject_once", "reject_always"}
	if approved {
		wanted = []string{"allow_once", "allow_always"}
	}
	for _, kind := range wanted {
		for _, o := range options {
			if option := obj(o); option["kind"] == kind {
				return text(option["optionId"])
			}
		}
	}
	return ""
}

// startACP is an ACP harness's process, with the machine's own sign-in and the variables it keeps.
func startACP(passEnv []string, command []string, cwd string) (*proc, error) {
	keep := map[string]string{}
	for _, name := range passEnv {
		if v, ok := os.LookupEnv(name); ok {
			keep[name] = v
		}
	}
	// The machine's own sign-in to the CLI lives in its home.
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	return startProc(command[0], command, cwd, cliEnv(home, keep))
}

func acpInitialize() map[string]any {
	return map[string]any{
		"protocolVersion":    1,
		"clientCapabilities": map[string]any{"fs": map[string]any{"readTextFile": false, "writeTextFile": false}, "terminal": false},
		"clientInfo":         map[string]any{"name": "agentarea-runner", "version": version},
	}
}

// acpRunnerReport is the models an ACP harness offers, from a session opened
// for the asking, so the client's page can pick the one its turns use.
func acpRunnerReport(ctx context.Context, cfg *Config, kind string, log *slog.Logger) (*runnerReport, error) {
	command, err := acpCommand(kind, cfg.ACPCommand)
	if err != nil {
		return nil, err
	}
	cwd := filepath.Join(cfg.Root, "models")
	if err := os.MkdirAll(cwd, 0o700); err != nil {
		return nil, err
	}
	p, err := startACP(cfg.PassEnv, command, cwd)
	if err != nil {
		return nil, err
	}
	var peer *rpcPeer
	peer = newPeer(p.stdin, command[0], true, log, func(string, map[string]any) {},
		func(id json.RawMessage, method string, _ map[string]any) {
			peer.respondError(id, "the runner does not answer "+method)
		})
	go func() {
		p.serve(log, peer.receive)
		peer.failAll(fmt.Errorf("%s exited", command[0]))
	}()
	stop := context.AfterFunc(ctx, func() { p.terminate(log) })
	defer stop()
	defer p.terminate(log)
	if _, err := peer.request("initialize", acpInitialize(), requestTimeout); err != nil {
		return nil, err
	}
	raw, err := peer.request("session/new", map[string]any{"cwd": cwd, "mcpServers": []any{}}, requestTimeout)
	if err != nil {
		return nil, err
	}
	options := list(decodeObject(raw)["configOptions"])
	models := acpModels(options)
	if len(models) == 0 {
		return nil, nil
	}
	report := &runnerReport{Models: []reportedModel{}}
	for _, m := range models {
		report.Models = append(report.Models, reportedModel{Name: m, ReasoningLevels: []string{}})
	}
	for _, o := range options {
		if option := obj(o); option["category"] == "model" {
			if current, ok := option["currentValue"].(string); ok {
				report.DefaultModel = &current
			}
			break
		}
	}
	return report, nil
}

type acpPermission struct {
	id      json.RawMessage
	options []any
}

// acpTurn is one turn of a harness that speaks the Agent Client Protocol
// (OpenCode, Gemini CLI, Goose, Qwen Code, Cursor, or a command of the
// machine's own), one process per turn. The task's session carries on through
// `session/load` when the agent can load one. A sandboxed turn asks a person
// about every permission the agent asks for; an unconfined one allows them.
type acpTurn struct {
	assign *turnAssign
	sink   sink
	label  string
	proc   *proc
	peer   *rpcPeer
	log    *slog.Logger
	// replaying is on while `session/load` replays the session's history, which is not this turn's.
	replaying atomic.Bool

	mu           sync.Mutex
	stream       *acpStream
	permissions  map[string]acpPermission
	sessionID    string
	interrupting bool
	ended        bool
}

func startACPTurn(cfg *Config, relayURL string, a *turnAssign, s sink, command []string, log *slog.Logger) (*acpTurn, error) {
	cwd, err := taskDir(cfg.Root, a.TaskID)
	if err != nil {
		return nil, err
	}
	p, err := startACP(cfg.PassEnv, command, cwd)
	if err != nil {
		return nil, err
	}
	t := &acpTurn{assign: a, sink: s, label: command[0], proc: p, log: log, stream: newACPStream(a.TurnID),
		permissions: map[string]acpPermission{}}
	t.peer = newPeer(p.stdin, t.label, true, log, t.notified, t.requested)
	go func() {
		p.serve(log, t.peer.receive)
		t.peer.failAll(fmt.Errorf("%s exited", t.label))
		if t.isInterrupting() {
			t.end(statusInterrupted, outcome{})
			return
		}
		t.end(statusFailed, failure(p.exitError()))
	}()
	go func() {
		if err := t.run(cwd, relayURL); err != nil {
			status := statusFailed
			if t.isInterrupting() {
				status = statusInterrupted
			}
			t.end(status, failure(err.Error()))
			p.terminate(log)
		}
	}()
	return t, nil
}

func (t *acpTurn) isInterrupting() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.interrupting
}

func (t *acpTurn) run(cwd, relayURL string) error {
	a := t.assign
	raw, err := t.peer.request("initialize", acpInitialize(), requestTimeout)
	if err != nil {
		return err
	}
	capabilities := obj(decodeObject(raw)["agentCapabilities"])
	if http, _ := obj(capabilities["mcpCapabilities"])["http"].(bool); !http {
		return fmt.Errorf("%s takes no HTTP MCP server, so the client's tools would be missing from its turns", t.label)
	}
	mcpServers := []any{map[string]any{"type": "http", "name": mcpServerName, "url": relayURL, "headers": []any{}}}
	resumed := false
	var session map[string]any
	if s := deref(a.SessionID); s != "" && capabilities["loadSession"] == true {
		t.replaying.Store(true)
		raw, err = t.peer.request("session/load", map[string]any{"sessionId": s, "cwd": cwd, "mcpServers": mcpServers}, requestTimeout)
		t.replaying.Store(false)
		if err != nil {
			return err
		}
		session = decodeObject(raw)
		t.mu.Lock()
		t.sessionID = s
		t.mu.Unlock()
		resumed = true
	} else {
		raw, err = t.peer.request("session/new", map[string]any{"cwd": cwd, "mcpServers": mcpServers}, requestTimeout)
		if err != nil {
			return err
		}
		session = decodeObject(raw)
		t.mu.Lock()
		t.sessionID = text(session["sessionId"])
		t.mu.Unlock()
	}
	sessionID := t.session()
	t.sink.started(sessionID)
	if m := deref(a.Model); m != "" {
		if err := t.pickModel(sessionID, m, list(session["configOptions"])); err != nil {
			return err
		}
	}
	prompt := a.Message
	if i := deref(a.Instructions); i != "" && !resumed {
		prompt = i + "\n\n" + a.Message
	}
	raw, err = t.peer.request("session/prompt",
		map[string]any{"sessionId": sessionID, "prompt": []any{map[string]any{"type": "text", "text": prompt}}}, 0)
	if err != nil {
		return err
	}
	t.mu.Lock()
	events := t.stream.flush()
	response := t.stream.response()
	t.mu.Unlock()
	for _, b := range events {
		t.sink.event(b)
	}
	stop := text(decodeObject(raw)["stopReason"])
	if stop == "" {
		stop = "end_turn"
	}
	switch {
	case stop == "cancelled" || t.isInterrupting():
		t.end(statusInterrupted, outcome{})
	case stop == "refusal":
		t.end(statusFailed, failure(t.label+" refused the turn"))
	default:
		t.end(statusCompleted, outcome{response: &response})
	}
	if err := t.proc.stdin.Close(); err != nil {
		t.log.Warn("Closing the ACP agent's input failed", "cli", t.label, "error", err.Error())
	}
	return nil
}

func (t *acpTurn) session() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.sessionID
}

// pickModel sets the turn's model: the session's model option, or `session/set_model` where it has none.
func (t *acpTurn) pickModel(sessionID, model string, configOptions []any) error {
	if option := acpModelOption(configOptions); option != "" {
		_, err := t.peer.request("session/set_config_option",
			map[string]any{"sessionId": sessionID, "configId": option, "value": model}, requestTimeout)
		return err
	}
	_, err := t.peer.request("session/set_model", map[string]any{"sessionId": sessionID, "modelId": model}, requestTimeout)
	return err
}

func (t *acpTurn) notified(method string, params map[string]any) {
	if method != "session/update" || t.replaying.Load() {
		return
	}
	t.mu.Lock()
	events := acpEvents(obj(params["update"]), t.stream)
	t.mu.Unlock()
	for _, b := range events {
		t.sink.event(b)
	}
}

func (t *acpTurn) requested(id json.RawMessage, method string, params map[string]any) {
	if method != "session/request_permission" {
		t.peer.respondError(id, "the runner does not answer "+method)
		return
	}
	options := list(params["options"])
	call := obj(params["toolCall"])
	if !sandboxed(t.assign) {
		t.answer(id, acpPermissionOption(options, true))
		return
	}
	requestID := t.assign.TurnID + "-" + rpcID(id)
	label := call["title"]
	if label == nil {
		label = call["kind"]
	}
	t.mu.Lock()
	t.permissions[requestID] = acpPermission{id: id, options: options}
	name := t.stream.toolName(text(call["toolCallId"]), label)
	t.mu.Unlock()
	t.sink.approval(approvalAsk{RequestID: requestID, ItemID: stringOrNil(call["toolCallId"]), Kind: "tool",
		ToolName: name, Arguments: obj(call["rawInput"])})
}

func (t *acpTurn) answer(id json.RawMessage, optionID string) {
	if optionID == "" {
		t.peer.respond(id, map[string]any{"outcome": map[string]any{"outcome": "cancelled"}})
		return
	}
	t.peer.respond(id, map[string]any{"outcome": map[string]any{"outcome": "selected", "optionId": optionID}})
}

func (t *acpTurn) steer(messageID, _ string) {
	// ACP takes one prompt at a time; the platform sends this one as the next turn.
	t.sink.steered(messageID, false)
}

func (t *acpTurn) cancel() {
	t.mu.Lock()
	t.interrupting = true
	pending := t.permissions
	t.permissions = map[string]acpPermission{}
	sessionID := t.sessionID
	t.mu.Unlock()
	for _, p := range pending {
		t.answer(p.id, "")
	}
	if sessionID != "" {
		t.peer.notify("session/cancel", map[string]any{"sessionId": sessionID})
	}
	time.AfterFunc(cancelGrace, func() {
		if t.proc.running() {
			t.log.Error("The ACP agent did not stop the turn; killing it", "cli", t.label, "turn_id", t.assign.TurnID)
			t.proc.kill(t.log)
		}
	})
}

func (t *acpTurn) decide(requestID string, approved bool) {
	t.mu.Lock()
	pending, ok := t.permissions[requestID]
	delete(t.permissions, requestID)
	t.mu.Unlock()
	if ok {
		t.answer(pending.id, acpPermissionOption(pending.options, approved))
	}
}

// stop waits for the process of an earlier turn to exit, killing it after grace.
func (t *acpTurn) stop(grace time.Duration) {
	waitExit(t.proc, grace)
	if t.proc.running() {
		t.proc.kill(t.log)
		waitExit(t.proc, grace)
	}
}

func (t *acpTurn) end(status string, o outcome) {
	t.mu.Lock()
	if t.ended {
		t.mu.Unlock()
		return
	}
	t.ended = true
	o.sessionID = t.sessionID
	t.mu.Unlock()
	t.sink.finished(status, o)
}
