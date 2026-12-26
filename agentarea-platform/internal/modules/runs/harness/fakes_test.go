package harness

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The fake CLIs are this test binary, run again by a script on PATH with
// HARNESS_FAKE naming the CLI it plays.
func TestMain(m *testing.M) {
	switch os.Getenv("HARNESS_FAKE") {
	case "codex":
		fakeCodex()
		os.Exit(0)
	case "claude":
		fakeClaude()
		os.Exit(0)
	case "acp":
		fakeACP()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// fakeCLI writes a script named name into dir that runs this binary as the fake CLI mode.
func fakeCLI(t *testing.T, dir, name, mode string) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(dir, name)
	content := fmt.Sprintf("#!/bin/sh\nexec env HARNESS_FAKE=%s '%s' \"$@\"\n", mode, exe)
	if err := os.WriteFile(script, []byte(content), 0o755); err != nil { //nolint:gosec // a test's executable script
		t.Fatal(err)
	}
	return script
}

// onPath puts fake codex and claude CLIs first on PATH.
func onPath(t *testing.T) {
	t.Helper()
	bin := t.TempDir()
	fakeCLI(t, bin, "codex", "codex")
	fakeCLI(t, bin, "claude", "claude")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func stdinLines() <-chan map[string]any {
	lines := make(chan map[string]any)
	go func() {
		defer close(lines)
		sc := bufio.NewScanner(os.Stdin)
		sc.Buffer(make([]byte, 1<<20), 16<<20)
		for sc.Scan() {
			var m map[string]any
			if json.Unmarshal(sc.Bytes(), &m) == nil {
				lines <- m
			}
		}
	}()
	return lines
}

func emit(v any) {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	if _, err := os.Stdout.Write(append(b, '\n')); err != nil {
		os.Exit(3)
	}
}

type jm = map[string]any

// fakeCodex is a `codex app-server` whose one turn runs a command and answers "Done".
func fakeCodex() {
	for m := range stdinLines() {
		id := m["id"]
		params := obj(m["params"])
		switch m["method"] {
		case "initialize":
			emit(jm{"id": id, "result": jm{}})
		case "thread/start", "thread/resume":
			cwd := text(params["cwd"])
			b, err := json.Marshal(params)
			if err != nil {
				panic(err)
			}
			if err := os.WriteFile(filepath.Join(cwd, ".thread.json"), b, 0o600); err != nil {
				panic(err)
			}
			if err := os.WriteFile(filepath.Join(cwd, "out.txt"), []byte("made by codex"), 0o600); err != nil {
				panic(err)
			}
			emit(jm{"id": id, "result": jm{"thread": jm{"id": "th1"}}})
		case "turn/start":
			emit(jm{"id": id, "result": jm{"turn": jm{"id": "tu1"}}})
			n := func(method string, p jm) {
				p["threadId"] = "th1"
				emit(jm{"method": method, "params": p})
			}
			n("item/started", jm{"turnId": "tu1", "item": jm{"type": "commandExecution", "id": "exec-1",
				"command": "/bin/bash -lc ls", "commandActions": []any{jm{"type": "listFiles", "command": "ls"}}}})
			n("item/commandExecution/outputDelta", jm{"turnId": "tu1", "itemId": "exec-1", "delta": "out.txt\n"})
			n("item/completed", jm{"turnId": "tu1", "item": jm{"type": "commandExecution", "id": "exec-1",
				"status": "completed", "aggregatedOutput": "out.txt\n", "exitCode": 0}})
			n("item/completed", jm{"turnId": "tu1", "item": jm{"type": "agentMessage", "id": "msg-1", "text": "Done", "phase": "final_answer"}})
			emit(jm{"method": "account/rateLimits/updated", "params": jm{"rateLimits": jm{"limitId": "codex_other",
				"primary": jm{"usedPercent": 99, "windowDurationMins": 300}}}})
			emit(jm{"method": "account/rateLimits/updated", "params": jm{"rateLimits": jm{"limitId": "codex",
				"primary":   jm{"usedPercent": 12, "windowDurationMins": 300, "resetsAt": 1798263212},
				"secondary": jm{"usedPercent": 40, "windowDurationMins": 10080, "resetsAt": 1798850012}}}})
			n("turn/completed", jm{"turn": jm{"id": "tu1", "status": "completed"}})
		}
	}
}

// fakeClaude is Claude Code in stream-json mode: it says hello, asks to run a
// command, answers with the decision it got, and with "wait" in the message
// starts another tool and waits for a file named release, or an interrupt.
func fakeClaude() {
	lines := stdinLines()
	first := <-lines
	message := text(obj(first["message"])["content"])
	emit(jm{"type": "system", "subtype": "init", "session_id": "sess-1"})
	emit(jm{"type": "stream_event", "event": jm{"type": "message_start", "message": jm{"id": "m1"}}})
	emit(jm{"type": "stream_event", "event": jm{"type": "content_block_delta", "delta": jm{"type": "text_delta", "text": "Hi"}}})
	emit(jm{"type": "assistant", "message": jm{"id": "m1", "content": []any{
		jm{"type": "text", "text": "Hi there"},
		jm{"type": "tool_use", "id": "tu1", "name": "Bash", "input": jm{"command": "ls"}},
	}}})
	emit(jm{"type": "rate_limit_event", "rate_limit_info": jm{"status": "allowed", "rateLimitType": "five_hour", "unifiedWindows": jm{
		"five_hour": jm{"utilization": 0.56, "resetsAt": 1798248600, "status": "allowed"},
		"seven_day": jm{"utilization": 0.37, "resetsAt": 1798315200, "status": "allowed"}}}})
	emit(jm{"type": "control_request", "request_id": "req-1", "request": jm{"subtype": "can_use_tool",
		"tool_name": "Bash", "input": jm{"command": "ls"}, "tool_use_id": "tu1"}})
	behavior := ""
	for m := range lines {
		if m["type"] == "control_response" {
			behavior = text(obj(obj(m["response"])["response"])["behavior"])
			break
		}
	}
	emit(jm{"type": "user", "message": jm{"content": []any{
		jm{"type": "tool_result", "tool_use_id": "ghost", "content": "late"},
		jm{"type": "tool_result", "tool_use_id": "tu1", "content": []any{jm{"type": "text", "text": behavior}}},
	}}})
	if strings.Contains(message, "wait") {
		emit(jm{"type": "assistant", "message": jm{"id": "m2", "content": []any{
			jm{"type": "tool_use", "id": "tu2", "name": "Sleep", "input": jm{}},
		}}})
		tick := time.NewTicker(20 * time.Millisecond)
	waiting:
		for {
			select {
			case m, ok := <-lines:
				if !ok {
					return
				}
				if m["type"] == "control_request" && obj(m["request"])["subtype"] == "interrupt" {
					emit(jm{"type": "result", "is_error": true, "result": "interrupted", "session_id": "sess-1"})
					for range lines {
					}
					return
				}
			case <-tick.C:
				if _, err := os.Stat("release"); err == nil {
					break waiting
				} else if !errors.Is(err, fs.ErrNotExist) {
					panic(err)
				}
			}
		}
	}
	if err := os.WriteFile("out.txt", []byte("made by claude"), 0o600); err != nil {
		panic(err)
	}
	emit(jm{"type": "result", "is_error": false, "result": "Done", "session_id": "sess-1"})
	for range lines {
	}
}

// fakeACP is an ACP agent that answers one prompt: a message, a tool call it
// asks permission for, the tool's result naming the option it was given, and
// a last message, then the end of the turn.
func fakeACP() {
	update := func(u jm) {
		emit(jm{"jsonrpc": "2.0", "method": "session/update", "params": jm{"sessionId": "s1", "update": u}})
	}
	var prompt any
	for m := range stdinLines() {
		params := obj(m["params"])
		switch {
		case m["method"] == "initialize":
			emit(jm{"jsonrpc": "2.0", "id": m["id"], "result": jm{"protocolVersion": 1,
				"agentCapabilities": jm{"loadSession": true, "mcpCapabilities": jm{"http": true}}}})
		case m["method"] == "session/new":
			servers := list(params["mcpServers"])
			if len(servers) > 0 {
				fmt.Fprint(os.Stderr, "mcp "+text(obj(servers[0])["url"]))
			}
			emit(jm{"jsonrpc": "2.0", "id": m["id"], "result": jm{"sessionId": "s1", "configOptions": []any{
				jm{"id": "model", "category": "model", "currentValue": "opencode/a-free",
					"options": []any{jm{"value": "opencode/a-free"}, jm{"value": "openrouter/b"}}},
			}}})
		case m["method"] == "session/prompt":
			prompt = m["id"]
			said := text(obj(list(params["prompt"])[0])["text"])
			update(jm{"sessionUpdate": "agent_message_chunk", "messageId": "m1", "content": jm{"type": "text", "text": said}})
			update(jm{"sessionUpdate": "tool_call", "toolCallId": "t1", "title": "Write file", "status": "pending", "rawInput": jm{"path": "a"}})
			emit(jm{"jsonrpc": "2.0", "id": 100, "method": "session/request_permission", "params": jm{"sessionId": "s1",
				"toolCall": jm{"toolCallId": "t1"}, "options": []any{jm{"optionId": "ok", "kind": "allow_once"}, jm{"optionId": "no", "kind": "reject_once"}}}})
		case m["id"] == float64(100):
			option := text(obj(obj(m["result"])["outcome"])["optionId"])
			update(jm{"sessionUpdate": "tool_call_update", "toolCallId": "t1", "status": "completed",
				"content": []any{jm{"type": "content", "content": jm{"type": "text", "text": option}}}})
			update(jm{"sessionUpdate": "agent_message_chunk", "messageId": "m2", "content": jm{"type": "text", "text": "Done"}})
			emit(jm{"jsonrpc": "2.0", "id": prompt, "result": jm{"stopReason": "end_turn"}})
		}
	}
}
