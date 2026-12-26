package harness

import (
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// shownCommand is the command a Codex command item ran, as a person would type it.
func shownCommand(item map[string]any) string {
	var inner []string
	for _, a := range list(item["commandActions"]) {
		if c, ok := obj(a)["command"].(string); ok {
			inner = append(inner, c)
		}
	}
	if len(inner) > 0 {
		return strings.Join(inner, " && ")
	}
	return text(item["command"])
}

// codexEvents is what a `codex app-server` notification adds to the turn.
// fileChanges keeps each file change's paths from its start, since its
// approval request carries none.
func codexEvents(method string, params map[string]any, model string, fileChanges map[string]any) []body {
	switch method {
	case "item/agentMessage/delta":
		return []body{{"kind": "message.delta", "item_id": text(params["itemId"]), "text": text(params["delta"])}}
	case "item/commandExecution/outputDelta":
		return []body{{"kind": "tool.progress", "id": text(params["itemId"]), "name": "shell", "output": text(params["delta"])}}
	case "item/started", "item/completed":
	default:
		return nil
	}
	item := obj(params["item"])
	done := method == "item/completed"
	id := text(item["id"])
	switch item["type"] {
	case "agentMessage":
		if !done {
			return nil
		}
		b := body{"kind": "message", "item_id": id, "text": text(item["text"])}
		if model != "" {
			b["model"] = model
		}
		return []body{b}
	case "commandExecution":
		if !done {
			return []body{{"kind": "tool.call", "id": id, "name": "shell", "arguments": map[string]any{"command": shownCommand(item)}}}
		}
		code, isCode := item["exitCode"].(float64)
		var exit any
		if isCode {
			exit = int(code)
		}
		return []body{{"kind": "tool.result", "id": id, "name": "shell", "output": text(item["aggregatedOutput"]),
			"success": item["status"] == "completed" && isCode && code == 0, "exit_code": exit}}
	case "mcpToolCall":
		name := text(item["server"]) + "." + text(item["tool"])
		if !done {
			return []body{{"kind": "tool.call", "id": id, "name": name, "arguments": obj(item["arguments"])}}
		}
		result := item["result"]
		if result == nil {
			result = item["error"]
		}
		if result == nil {
			result = ""
		}
		out, err := json.Marshal(result)
		if err != nil {
			out = []byte(`""`)
		}
		return []body{{"kind": "tool.result", "id": id, "name": name, "output": string(out), "success": item["status"] == "completed"}}
	case "fileChange":
		changes := list(item["changes"])
		if changes == nil {
			changes = []any{}
		}
		fileChanges[id] = changes
		if done {
			lines := make([]string, 0, len(changes))
			for _, c := range changes {
				change := obj(c)
				lines = append(lines, text(obj(change["kind"])["type"])+" "+text(change["path"]))
			}
			return []body{{"kind": "tool.result", "id": id, "name": "apply_patch", "output": strings.Join(lines, "\n"),
				"success": item["status"] == "completed"}}
		}
		shown := make([]any, 0, len(changes))
		for _, c := range changes {
			change := obj(c)
			s := map[string]any{"path": change["path"]}
			if k, ok := obj(change["kind"])["type"]; ok {
				s["kind"] = k
			}
			shown = append(shown, s)
		}
		return []body{{"kind": "tool.call", "id": id, "name": "apply_patch", "arguments": map[string]any{"changes": shown}}}
	}
	return nil
}

type codexApproval struct {
	rpcID  json.RawMessage
	method string
	params map[string]any
}

type pendingSteer struct{ messageID, text string }

// codexTurn is one Codex turn on a thread of a shared `codex app-server`.
type codexTurn struct {
	server *codexServer
	assign *turnAssign
	sink   sink

	mu            sync.Mutex
	threadID      string
	codexTurnID   string
	pendingSteers []pendingSteer
	cancelled     bool
	ended         bool
	stopTimer     *time.Timer
	response      *string
	errMsg        string
	fileChanges   map[string]any
	approvals     map[string]codexApproval
}

func newCodexTurn(server *codexServer, a *turnAssign, s sink) *codexTurn {
	t := &codexTurn{server: server, assign: a, sink: s, fileChanges: map[string]any{}, approvals: map[string]codexApproval{}}
	server.mu.Lock()
	server.turns[t] = struct{}{}
	server.mu.Unlock()
	return t
}

func (t *codexTurn) ids() (thread, turn string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.threadID, t.codexTurnID
}

func (t *codexTurn) steer(messageID, text string) {
	t.mu.Lock()
	if t.codexTurnID == "" {
		t.pendingSteers = append(t.pendingSteers, pendingSteer{messageID, text})
		t.mu.Unlock()
		return
	}
	t.mu.Unlock()
	go t.sendSteer(messageID, text)
}

func (t *codexTurn) cancel() {
	t.mu.Lock()
	t.cancelled = true
	thread, turn := t.threadID, t.codexTurnID
	if t.stopTimer == nil {
		t.stopTimer = time.AfterFunc(cancelGrace, func() {
			t.mu.Lock()
			ended := t.ended
			t.mu.Unlock()
			if !ended {
				t.server.log.Error("Codex did not stop the turn; ending it here", "turn_id", t.assign.TurnID)
				t.end(statusInterrupted, outcome{})
			}
		})
	}
	t.mu.Unlock()
	if thread != "" && turn != "" {
		go func() {
			if _, err := t.server.peer.request("turn/interrupt", map[string]any{"threadId": thread, "turnId": turn}, requestTimeout); err != nil {
				t.server.log.Error("Codex refused to interrupt the turn", "turn_id", t.assign.TurnID, "error", err.Error())
			}
		}()
	}
}

func (t *codexTurn) decide(requestID string, approved bool) {
	t.mu.Lock()
	pending, ok := t.approvals[requestID]
	delete(t.approvals, requestID)
	t.mu.Unlock()
	if !ok {
		return
	}
	peer := t.server.peer
	switch pending.method {
	case "item/permissions/requestApproval":
		perms := any(map[string]any{})
		if approved {
			perms = pending.params["permissions"]
		}
		peer.respond(pending.rpcID, map[string]any{"permissions": perms, "scope": "turn"})
	case "mcpServer/elicitation/request":
		if approved {
			peer.respond(pending.rpcID, map[string]any{"action": "accept", "content": map[string]any{}, "_meta": nil})
		} else {
			peer.respond(pending.rpcID, map[string]any{"action": "decline", "content": nil, "_meta": nil})
		}
	default:
		decision := "decline"
		if approved {
			decision = "accept"
		}
		peer.respond(pending.rpcID, map[string]any{"decision": decision})
	}
}

func (t *codexTurn) start(cfg *Config, relayURL string) error {
	a := t.assign
	cwd, err := taskDir(cfg.Root, a.TaskID)
	if err != nil {
		return err
	}
	unconfined := !sandboxed(a)
	params := map[string]any{
		"cwd":            cwd,
		"approvalPolicy": "on-request",
		"config": map[string]any{
			"mcp_servers": map[string]any{
				// required: Codex otherwise starts the turn while the server is
				// still connecting and leaves the whole tool set out of it.
				// approve: the platform's policy engine already decides every
				// call on this server; a second prompt from Codex only parks
				// the task in waiting_for_approval.
				mcpServerName: map[string]any{"url": relayURL, "required": true, "default_tools_approval_mode": "approve"},
			},
		},
	}
	if unconfined {
		params["approvalPolicy"] = "never"
		params["sandbox"] = "danger-full-access"
	}
	if i := deref(a.Instructions); i != "" {
		params["developerInstructions"] = i
	}
	method := "thread/start"
	if s := deref(a.SessionID); s != "" {
		method = "thread/resume"
		params["threadId"] = s
		params["excludeTurns"] = true
	} else if m := deref(a.Model); m != "" {
		params["model"] = m
	}
	raw, err := t.server.peer.request(method, params, requestTimeout)
	if err != nil {
		return err
	}
	threadID := text(obj(decodeObject(raw)["thread"])["id"])
	t.mu.Lock()
	t.threadID = threadID
	ended := t.ended
	t.mu.Unlock()
	if ended {
		return nil
	}
	t.server.mu.Lock()
	t.server.byThread[threadID] = t
	t.server.mu.Unlock()
	t.sink.started(threadID)
	turnParams := map[string]any{
		"threadId": threadID,
		"input":    []any{map[string]any{"type": "text", "text": a.Message, "text_elements": []any{}}},
	}
	if m := deref(a.Model); m != "" {
		turnParams["model"] = m
	}
	if e := deref(a.ReasoningEffort); e != "" {
		turnParams["effort"] = e
	}
	raw, err = t.server.peer.request("turn/start", turnParams, requestTimeout)
	if err != nil {
		return err
	}
	t.mu.Lock()
	t.codexTurnID = text(obj(decodeObject(raw)["turn"])["id"])
	cancelled := t.cancelled
	t.mu.Unlock()
	if cancelled {
		t.cancel()
	}
	t.mu.Lock()
	ended = t.ended
	steers := t.pendingSteers
	t.pendingSteers = nil
	t.mu.Unlock()
	if ended {
		return nil
	}
	for _, s := range steers {
		go t.sendSteer(s.messageID, s.text)
	}
	return nil
}

func (t *codexTurn) onNotification(method string, params map[string]any) {
	t.mu.Lock()
	events := codexEvents(method, params, deref(t.assign.Model), t.fileChanges)
	for _, b := range events {
		if b["kind"] == "message" {
			phase, has := obj(params["item"])["phase"]
			if !has || phase == nil || phase == "final_answer" {
				r := b["text"].(string)
				t.response = &r
			}
		}
	}
	if method == "error" && params["willRetry"] == false {
		t.errMsg = "codex error"
		if m, ok := obj(params["error"])["message"]; ok && m != nil {
			t.errMsg = text(m)
		}
	}
	response, errMsg := t.response, t.errMsg
	t.mu.Unlock()
	for _, b := range events {
		t.sink.event(b)
	}
	if method != "turn/completed" {
		return
	}
	turn := obj(params["turn"])
	switch text(turn["status"]) {
	case statusCompleted:
		r := ""
		if response != nil {
			r = *response
		}
		t.end(statusCompleted, outcome{response: &r})
	case statusInterrupted:
		t.end(statusInterrupted, outcome{})
	default:
		msg := "turn failed"
		if m, ok := obj(turn["error"])["message"]; ok && m != nil {
			msg = text(m)
		} else if errMsg != "" {
			msg = errMsg
		}
		t.end(statusFailed, failure(msg))
	}
}

func (t *codexTurn) onRequest(id json.RawMessage, method string, params map[string]any) {
	requestID := rpcID(id)
	itemID := stringOrNil(params["itemId"])
	reason := stringOrNil(params["reason"])
	var ask approvalAsk
	switch {
	case method == "item/commandExecution/requestApproval" && params["networkApprovalContext"] != nil:
		// A command reached a host off the allowlist; allowing it lets this request through.
		network := obj(params["networkApprovalContext"])
		ask = approvalAsk{Kind: "command", ToolName: "network",
			Arguments: map[string]any{"host": network["host"], "protocol": network["protocol"]}}
	case method == "item/commandExecution/requestApproval":
		ask = approvalAsk{ItemID: itemID, Kind: "command", ToolName: "shell",
			Arguments: map[string]any{"command": shownCommand(params), "cwd": params["cwd"]}}
	case method == "item/fileChange/requestApproval":
		changes := any([]any{})
		t.mu.Lock()
		if s, ok := itemID.(string); ok {
			if c, ok := t.fileChanges[s]; ok {
				changes = c
			}
		}
		t.mu.Unlock()
		ask = approvalAsk{ItemID: itemID, Kind: "file_change", ToolName: "apply_patch",
			Arguments: map[string]any{"changes": changes}}
	case method == "item/permissions/requestApproval":
		perms := params["permissions"]
		if perms == nil {
			perms = map[string]any{}
		}
		ask = approvalAsk{ItemID: itemID, Kind: "command", ToolName: "permissions",
			Arguments: map[string]any{"permissions": perms}}
	case method == "mcpServer/elicitation/request":
		args := map[string]any{"message": params["message"]}
		if u, ok := params["url"]; ok && u != nil && u != "" {
			args["url"] = u
		}
		ask = approvalAsk{Kind: "tool", ToolName: text(params["serverName"]) + " tool", Arguments: args}
		reason = stringOrNil(params["message"])
	default:
		t.server.peer.respondError(id, "the runner does not answer "+method)
		return
	}
	ask.RequestID, ask.Reason = requestID, reason
	t.mu.Lock()
	t.approvals[requestID] = codexApproval{rpcID: id, method: method, params: params}
	t.mu.Unlock()
	t.sink.approval(ask)
}

func (t *codexTurn) end(status string, o outcome) {
	t.mu.Lock()
	if t.ended {
		t.mu.Unlock()
		return
	}
	t.ended = true
	if t.stopTimer != nil {
		t.stopTimer.Stop()
	}
	thread := t.threadID
	t.mu.Unlock()
	s := t.server
	s.mu.Lock()
	if thread != "" && s.byThread[thread] == t {
		delete(s.byThread, thread)
	}
	delete(s.turns, t)
	stop := s.retired && len(s.turns) == 0
	o.sessionID, o.plan = thread, s.plan
	s.mu.Unlock()
	if stop {
		s.stop()
	}
	t.sink.finished(status, o)
}

func (t *codexTurn) sendSteer(messageID, text string) {
	thread, turn := t.ids()
	_, err := t.server.peer.request("turn/steer", map[string]any{
		"threadId": thread, "expectedTurnId": turn,
		"input": []any{map[string]any{"type": "text", "text": text, "text_elements": []any{}}},
	}, requestTimeout)
	if err != nil {
		t.server.log.Warn("Codex refused a steer", "turn_id", t.assign.TurnID, "error", err.Error())
		t.sink.steered(messageID, false)
		return
	}
	t.sink.steered(messageID, true)
}

// notifiedTurn is the turn of turns a Codex notification belongs to: the one
// with its thread and turn id. A thread resumed for a new turn while its
// earlier, stopped turn winds down hears both; latest is the thread's newest
// turn, which takes what carries no turn id and what arrives before its own
// turn id is known.
func notifiedTurn(turns []*codexTurn, latest *codexTurn, params map[string]any) *codexTurn {
	threadID, ok := params["threadId"].(string)
	if !ok {
		return nil
	}
	turnID, ok := params["turnId"].(string)
	if !ok {
		if _, has := params["turnId"]; !has || params["turnId"] == nil {
			turnID, ok = obj(params["turn"])["id"].(string)
		}
	}
	if !ok {
		return latest
	}
	for _, t := range turns {
		if thread, turn := t.ids(); thread == threadID && turn == turnID {
			return t
		}
	}
	if latest != nil {
		if _, turn := latest.ids(); turn == "" {
			return latest
		}
	}
	return nil
}

// codexServer is one `codex app-server` for one person's CLI home, shared by
// their tasks' turns. It keeps the config it started with: a thread it loaded
// keeps the network allowlist of that config, so a changed config retires the
// server and the next turn starts a new one.
type codexServer struct {
	config string
	peer   *rpcPeer
	proc   *proc
	log    *slog.Logger
	onExit func()
	ready  chan struct{}
	// readyErr is set before ready closes.
	readyErr error

	mu       sync.Mutex
	byThread map[string]*codexTurn
	turns    map[*codexTurn]struct{}
	// plan is the login's subscription as Codex last said; it names no turn.
	plan *planUsage
	// retired takes no more turns; it stops once its last one ends.
	retired bool
	closed  bool
}

func startCodexServer(home, config string, log *slog.Logger, onExit func()) (*codexServer, error) {
	p, err := startProc(kindCodex, []string{"codex", "app-server"}, home, cliEnv(home, map[string]string{"CODEX_HOME": home}))
	if err != nil {
		return nil, err
	}
	s := &codexServer{config: config, proc: p, log: log, onExit: onExit, ready: make(chan struct{}),
		byThread: map[string]*codexTurn{}, turns: map[*codexTurn]struct{}{}}
	s.peer = newPeer(p.stdin, "codex app-server", false, log,
		func(method string, params map[string]any) {
			if method == "account/rateLimits/updated" {
				if plan := codexPlan(params, time.Now()); plan != nil {
					s.mu.Lock()
					s.plan = plan
					s.mu.Unlock()
				}
				return
			}
			if t := s.turnOf(params); t != nil {
				t.onNotification(method, params)
			}
		},
		func(id json.RawMessage, method string, params map[string]any) {
			if t := s.turnOf(params); t != nil {
				t.onRequest(id, method, params)
				return
			}
			s.peer.respondError(id, "no turn of this runner asked for "+method)
		})
	go func() {
		p.serve(log, s.peer.receive)
		s.close(p.exitError())
	}()
	go func() {
		s.readyErr = s.initialize()
		close(s.ready)
	}()
	return s, nil
}

// turnOf is the turn a notification or request of the server is about; one of an earlier turn on the thread is not the current one's.
func (s *codexServer) turnOf(params map[string]any) *codexTurn {
	s.mu.Lock()
	turns := make([]*codexTurn, 0, len(s.turns))
	for t := range s.turns {
		turns = append(turns, t)
	}
	var latest *codexTurn
	if thread, ok := params["threadId"].(string); ok {
		latest = s.byThread[thread]
	}
	s.mu.Unlock()
	t := notifiedTurn(turns, latest, params)
	if t == nil {
		if _, ok := params["threadId"].(string); ok {
			s.log.Debug("Codex said something of a turn this machine no longer runs")
		}
	}
	return t
}

func (s *codexServer) close(message string) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	turns := make([]*codexTurn, 0, len(s.turns))
	for t := range s.turns {
		turns = append(turns, t)
	}
	s.mu.Unlock()
	s.peer.failAll(errors.New(message))
	for _, t := range turns {
		t.end(statusFailed, failure(message))
	}
	s.onExit()
}

// retire gives the server up for one with a new config; it stops when its turns end.
func (s *codexServer) retire() {
	s.mu.Lock()
	s.retired = true
	idle := len(s.turns) == 0
	s.mu.Unlock()
	if idle {
		s.stop()
	}
}

func (s *codexServer) stop() { s.proc.terminate(s.log) }

func (s *codexServer) initialize() error {
	_, err := s.peer.request("initialize", map[string]any{
		"clientInfo": map[string]any{"name": "agentarea_runner", "title": "AgentArea runner", "version": version},
		"capabilities": map[string]any{
			"experimentalApi":    false,
			"requestAttestation": false,
			"optOutNotificationMethods": []string{
				"turn/moderationMetadata", "remoteControl/status/changed", "mcpServer/startupStatus/updated",
			},
		},
	}, requestTimeout)
	if err != nil {
		return err
	}
	s.peer.notify("initialized", nil)
	return nil
}
