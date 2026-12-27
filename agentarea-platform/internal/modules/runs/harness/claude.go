package harness

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"
)

// messageTracker is the message a Claude stream's deltas belong to; an empty id leaves it as it is.
type messageTracker interface {
	currentMessage(id string) string
}

// claudeEvents is what a Claude Code stream-json line adds to the turn.
func claudeEvents(event map[string]any, stream messageTracker) []body {
	switch event["type"] {
	case "stream_event":
		inner := obj(event["event"])
		if inner["type"] == "message_start" {
			id, _ := obj(inner["message"])["id"].(string)
			stream.currentMessage(id)
			return nil
		}
		delta := obj(inner["delta"])
		if inner["type"] == "content_block_delta" && delta["type"] == "text_delta" {
			return []body{{"kind": "message.delta", "item_id": stream.currentMessage(""), "text": text(delta["text"])}}
		}
		return nil
	case "assistant":
		message := obj(event["message"])
		var out []body
		for _, raw := range list(message["content"]) {
			block := obj(raw)
			switch block["type"] {
			case "text":
				if t := text(block["text"]); t != "" {
					b := body{"kind": "message", "item_id": text(message["id"]), "text": t}
					if m := text(message["model"]); m != "" {
						b["model"] = m
					}
					out = append(out, b)
				}
			case "tool_use":
				out = append(out, body{"kind": "tool.call", "id": text(block["id"]), "name": text(block["name"]),
					"arguments": obj(block["input"])})
			}
		}
		return out
	case "user":
		var out []body
		for _, raw := range list(obj(event["message"])["content"]) {
			block := obj(raw)
			if block["type"] != "tool_result" {
				continue
			}
			output := text(block["content"])
			if parts, ok := block["content"].([]any); ok {
				texts := make([]string, 0, len(parts))
				for _, p := range parts {
					texts = append(texts, text(obj(p)["text"]))
				}
				output = strings.Join(texts, "\n")
			}
			isError, _ := block["is_error"].(bool)
			out = append(out, body{"kind": "tool.result", "id": text(block["tool_use_id"]), "name": "tool",
				"output": output, "success": !isError})
		}
		return out
	}
	return nil
}

// claudeTurn is one Claude Code process per turn, in stream-json mode, resuming the task's session.
type claudeTurn struct {
	assign *turnAssign
	sink   sink
	proc   *proc
	log    *slog.Logger
	// messageID is only the reading goroutine's.
	messageID string

	mu           sync.Mutex
	ended        bool
	interrupting bool
	stdinClosed  bool
	sessionID    string
	approvals    map[string]map[string]any
}

func startClaudeTurn(cfg *Config, relayURL string, a *turnAssign, s sink, log *slog.Logger) (*claudeTurn, error) {
	home, _, err := profileHome(cfg, kindClaude, a)
	if err != nil {
		return nil, err
	}
	mcp, err := json.Marshal(map[string]any{"mcpServers": map[string]any{mcpServerName: map[string]any{"type": "http", "url": relayURL}}})
	if err != nil {
		return nil, err
	}
	mcpFile, err := privateFile(home, "mcp-"+a.TaskID+".json", string(mcp))
	if err != nil {
		return nil, err
	}
	settings, err := claudeSettings(cfg)
	if err != nil {
		return nil, err
	}
	settingsJSON, err := json.Marshal(settings)
	if err != nil {
		return nil, err
	}
	settingsFile, err := privateFile(home, "settings.json", string(settingsJSON))
	if err != nil {
		return nil, err
	}
	mode := "bypassPermissions"
	if sandboxed(a) {
		mode = "acceptEdits"
	}
	args := []string{"claude", "-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose",
		"--include-partial-messages", "--permission-prompt-tool", "stdio", "--permission-mode", mode,
		"--mcp-config", mcpFile, "--settings", settingsFile,
		// Each call is judged by the platform for the turn's actor.
		"--allowedTools", "mcp__" + mcpServerName}
	if cfg.Personal {
		// The folder's own settings may name hooks, which run outside the sandbox, and rules
		// that let commands out of it: whoever commits to the project would have them run here.
		args = append(args, "--setting-sources", "user", "--strict-mcp-config")
	}
	if m := deref(a.Model); m != "" {
		args = append(args, "--model", m)
	}
	if e := deref(a.ReasoningEffort); e != "" {
		args = append(args, "--effort", e)
	}
	if i := deref(a.Instructions); i != "" {
		args = append(args, "--append-system-prompt", i)
	}
	if s := deref(a.SessionID); s != "" {
		args = append(args, "--resume", s)
	}
	cwd, _, err := turnDir(cfg, a)
	if err != nil {
		return nil, err
	}
	env := cliEnv(home, map[string]string{"CLAUDE_CONFIG_DIR": home})
	if cfg.Personal {
		// Every turn here is the owner's: the CLI is theirs, with their login.
		own, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		env = cliEnv(own, nil)
	}
	p, err := startProc(kindClaude, args, cwd, env)
	if err != nil {
		return nil, err
	}
	t := &claudeTurn{assign: a, sink: s, proc: p, log: log, approvals: map[string]map[string]any{}}
	go func() {
		p.serve(log, t.receive)
		t.mu.Lock()
		interrupting := t.interrupting
		t.mu.Unlock()
		if interrupting {
			t.end(statusInterrupted, outcome{})
			return
		}
		t.end(statusFailed, failure(p.exitError()))
	}()
	t.write(map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": a.Message}, "parent_tool_use_id": nil})
	return t, nil
}

func (t *claudeTurn) steer(messageID, _ string) {
	// Claude answers a message written mid-turn as an exchange of its own, after
	// this turn's result; refused, the platform sends it as the next turn.
	t.sink.steered(messageID, false)
}

func (t *claudeTurn) cancel() {
	t.mu.Lock()
	t.interrupting = true
	t.mu.Unlock()
	t.write(map[string]any{"type": "control_request", "request_id": fmt.Sprintf("interrupt-%d", time.Now().UnixMilli()),
		"request": map[string]any{"subtype": "interrupt"}})
	time.AfterFunc(cancelGrace, func() {
		if t.proc.running() {
			t.log.Error("Claude did not stop the turn; killing it", "turn_id", t.assign.TurnID)
			t.proc.kill(t.log)
		}
	})
}

// stop waits for the process of an earlier turn to exit, killing it after grace.
func (t *claudeTurn) stop(grace time.Duration) {
	waitExit(t.proc, grace)
	if t.proc.running() {
		t.log.Error("Claude of an earlier turn still running; killing it", "turn_id", t.assign.TurnID)
		t.proc.kill(t.log)
		waitExit(t.proc, grace)
	}
}

func waitExit(p *proc, grace time.Duration) {
	timer := time.NewTimer(grace)
	defer timer.Stop()
	select {
	case <-p.exited:
	case <-timer.C:
	}
}

func (t *claudeTurn) decide(requestID string, approved bool) {
	t.mu.Lock()
	request, ok := t.approvals[requestID]
	delete(t.approvals, requestID)
	t.mu.Unlock()
	if !ok {
		return
	}
	response := map[string]any{"behavior": "deny", "message": "A person denied this."}
	if approved {
		response = map[string]any{"behavior": "allow", "updatedInput": obj(request["input"])}
	}
	t.write(map[string]any{"type": "control_response",
		"response": map[string]any{"subtype": "success", "request_id": requestID, "response": response}})
}

func (t *claudeTurn) write(message any) {
	b, err := json.Marshal(message)
	if err != nil {
		t.log.Error("Could not encode a message to claude", "error", err.Error())
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.stdinClosed {
		return
	}
	if _, err := t.proc.stdin.Write(append(b, '\n')); err != nil {
		t.log.Warn("Writing to claude failed", "turn_id", t.assign.TurnID, "error", err.Error())
	}
}

func (t *claudeTurn) currentMessage(id string) string {
	if id != "" {
		t.messageID = id
	}
	return t.messageID
}

func (t *claudeTurn) receive(line []byte) {
	var event map[string]any
	if json.Unmarshal(line, &event) != nil || event == nil {
		return
	}
	for _, b := range claudeEvents(event, t) {
		t.sink.event(b)
	}
	request := obj(event["request"])
	switch {
	case event["type"] == "system" && event["subtype"] == "init":
		id := text(event["session_id"])
		t.mu.Lock()
		t.sessionID = id
		t.mu.Unlock()
		t.sink.started(id)
	case event["type"] == "control_request" && request["subtype"] == "can_use_tool":
		requestID := text(event["request_id"])
		t.mu.Lock()
		t.approvals[requestID] = request
		t.mu.Unlock()
		t.sink.approval(approvalAsk{RequestID: requestID, ItemID: stringOrNil(request["tool_use_id"]), Kind: "tool",
			ToolName: text(request["tool_name"]), Arguments: obj(request["input"]), Reason: stringOrNil(request["decision_reason"])})
	case event["type"] == "control_request":
		t.write(map[string]any{"type": "control_response", "response": map[string]any{
			"subtype": "error", "request_id": event["request_id"],
			"error": "the runner does not answer " + text(request["subtype"]),
		}})
	case event["type"] == "result":
		t.mu.Lock()
		if s, ok := event["session_id"]; ok && s != nil {
			t.sessionID = text(s)
		}
		interrupting := t.interrupting
		t.mu.Unlock()
		isError, _ := event["is_error"].(bool)
		switch {
		case !isError:
			r := text(event["result"])
			t.end(statusCompleted, outcome{response: &r})
		case interrupting:
			t.end(statusInterrupted, outcome{})
		default:
			msg := "claude failed"
			if r, ok := event["result"]; ok && r != nil {
				msg = text(r)
			}
			t.end(statusFailed, failure(msg))
		}
		t.mu.Lock()
		if !t.stdinClosed {
			t.stdinClosed = true
			if err := t.proc.stdin.Close(); err != nil {
				t.log.Warn("Closing claude's input failed", "turn_id", t.assign.TurnID, "error", err.Error())
			}
		}
		t.mu.Unlock()
	}
}

func (t *claudeTurn) end(status string, o outcome) {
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
