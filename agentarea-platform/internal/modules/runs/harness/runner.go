package harness

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// writeTimeout bounds one frame's write to the platform.
const writeTimeout = 10 * time.Second

// socket is one of a client's sockets to the platform.
type socket struct {
	ws  *websocket.Conn
	ctx context.Context
}

func (s *socket) write(frame map[string]any) error {
	b, err := json.Marshal(frame)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(s.ctx, writeTimeout)
	defer cancel()
	return s.ws.Write(ctx, websocket.MessageText, b)
}

type openCall struct{ id, name string }

// running is a turn this runner runs: its position counter and the CLI driving it.
type running struct {
	assign  *turnAssign
	seq     int64
	control control
	// dropped: the platform gave the turn away while this runner was disconnected.
	dropped bool
	// cancelled: the platform stopped the turn, maybe before its CLI started.
	cancelled bool
	// open are the tool calls the CLI started and has not answered.
	open []openCall
}

func (r *running) isOpen(id string) bool {
	for _, c := range r.open {
		if c.id == id {
			return true
		}
	}
	return false
}

func (r *running) close(id string) {
	for i, c := range r.open {
		if c.id == id {
			r.open = append(r.open[:i], r.open[i+1:]...)
			return
		}
	}
}

// queuedWhileAway is what waits for the next `welcome` when the socket is
// closed: a turn's end. The platform gives every running turn away on
// reconnect, unless its welcome keeps it, so what those turns report
// meanwhile is dropped rather than queued.
func queuedWhileAway(frame map[string]any) bool { return frame["type"] == "turn.finished" }

// runner is one client's turns on this machine. It outlives its sockets: when
// the platform dials again for the client, the new socket takes over the same
// turns. Frames that find no welcomed socket are dropped, except those
// queuedWhileAway keeps for after the next welcome.
type runner struct {
	m        *Machine
	clientID string
	kind     string
	log      *slog.Logger

	mu           sync.Mutex
	sock         *socket
	welcomed     bool
	stopPing     context.CancelFunc
	outbox       []map[string]any
	running      map[string]*running
	codexServers map[string]*codexServer
	// claudeTurns is each task's latest Claude process, which a new turn of the task waits out.
	claudeTurns map[string]*claudeTurn
	acpTurns    map[string]*acpTurn
}

func newRunner(m *Machine, clientID, kind string) *runner {
	return &runner{m: m, clientID: clientID, kind: kind, log: m.log.With("client_id", clientID, "harness", kind),
		running: map[string]*running{}, codexServers: map[string]*codexServer{},
		claudeTurns: map[string]*claudeTurn{}, acpTurns: map[string]*acpTurn{}}
}

func (r *runner) turnOf(taskID string) *turnAssign {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, run := range r.running {
		if run.assign.TaskID == taskID && !run.dropped {
			return run.assign
		}
	}
	return nil
}

// serve runs ws as the client's socket until it closes; a newer socket replaces it.
func (r *runner) serve(ctx context.Context, ws *websocket.Conn) {
	s := &socket{ws: ws, ctx: ctx}
	if !r.attach(s) {
		return
	}
	for {
		typ, data, err := ws.Read(ctx)
		if err != nil {
			r.log.Info("Socket closed", "reason", websocket.CloseStatus(err).String(), "error", err.Error())
			break
		}
		var frame map[string]any
		if typ != websocket.MessageText || json.Unmarshal(data, &frame) != nil || frame == nil {
			r.log.Error("The platform sent something else than a frame; closing the socket")
			r.closeSocket(s, websocket.StatusUnsupportedData, "not a frame")
			break
		}
		r.receive(s, frame)
	}
	r.detach(s)
}

// attach makes s the client's socket and says hello on it; an older socket is closed.
func (r *runner) attach(s *socket) bool {
	report := r.m.report(r.kind)
	r.mu.Lock()
	old := r.sock
	r.sock, r.welcomed = s, false
	if r.stopPing != nil {
		r.stopPing()
		r.stopPing = nil
	}
	turns := make([]string, 0, len(r.running))
	for id := range r.running {
		turns = append(turns, id)
	}
	hello := map[string]any{"type": "hello", "capacity": r.m.cfg.Capacity, "version": version, "turns": turns}
	if report != nil {
		hello["models"], hello["default_model"] = report.Models, report.DefaultModel
	}
	err := s.write(hello)
	if err != nil {
		r.sock = nil
	}
	r.mu.Unlock()
	if old != nil {
		r.log.Info("A newer socket replaces the client's socket")
		go r.closeSocket(old, websocket.StatusGoingAway, "replaced by a newer socket")
	}
	if err != nil {
		r.log.Error("Could not say hello on the socket", "error", err.Error())
		r.closeSocket(s, websocket.StatusInternalError, "")
		return false
	}
	return true
}

func (r *runner) detach(s *socket) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.sock != s {
		return
	}
	r.sock, r.welcomed = nil, false
	if r.stopPing != nil {
		r.stopPing()
		r.stopPing = nil
	}
}

func (r *runner) closeSocket(s *socket, code websocket.StatusCode, reason string) {
	if err := s.ws.Close(code, reason); err != nil {
		r.log.Debug("Closing a socket", "code", int(code), "error", err.Error())
	}
}

func (r *runner) send(frame map[string]any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sendLocked(frame)
}

// sendLocked sends frame on the welcomed socket, or keeps it for the next one when queuedWhileAway.
func (r *runner) sendLocked(frame map[string]any) {
	if r.sock != nil && r.welcomed {
		err := r.sock.write(frame)
		if err == nil {
			return
		}
		r.log.Warn("Could not send a frame", "type", frame["type"], "error", err.Error())
	}
	if queuedWhileAway(frame) {
		r.outbox = append(r.outbox, frame)
	}
}

func (r *runner) current(s *socket) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.sock == s
}

// receive handles a frame of socket s; one of a socket a newer one replaced is stale.
func (r *runner) receive(s *socket, frame map[string]any) {
	if !r.current(s) {
		r.log.Info("Dropped a frame of a replaced socket", "type", logged(frame["type"]))
		return
	}
	switch frame["type"] {
	case "welcome":
		r.onWelcome(s, frame)
	case "turn.assign":
		a, err := checkedAssign(frame)
		if err != nil {
			r.log.Error("Refused a turn", "error", logged(err))
			if id, ok := frame["turn_id"].(string); ok {
				r.send(map[string]any{"type": "turn.finished", "turn_id": id, "status": statusFailed,
					"response": nil, "error": err.Error(), "session_id": nil})
			}
			return
		}
		r.start(a)
	case "turn.steer":
		run := r.held(frame["turn_id"])
		if c := r.controlOf(run); c != nil {
			c.steer(text(frame["message_id"]), text(frame["text"]))
			return
		}
		r.send(map[string]any{"type": "steer.rejected", "turn_id": frame["turn_id"], "message_id": frame["message_id"]})
	case "turn.cancel":
		run := r.held(frame["turn_id"])
		if run == nil {
			return
		}
		r.mu.Lock()
		run.cancelled = true
		c := run.control
		r.mu.Unlock()
		if c != nil {
			c.cancel()
		}
	case "approval.decision":
		if c := r.controlOf(r.held(frame["turn_id"])); c != nil {
			approved, _ := frame["approved"].(bool)
			c.decide(text(frame["request_id"]), approved)
		}
	default:
		r.log.Error("Unknown frame", "type", logged(frame["type"]))
	}
}

func (r *runner) held(turnID any) *running {
	id, ok := turnID.(string)
	if !ok {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running[id]
}

func (r *runner) controlOf(run *running) control {
	if run == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return run.control
}

func (r *runner) onWelcome(s *socket, frame map[string]any) {
	kept := map[string]bool{}
	for _, t := range list(frame["turns"]) {
		if id, ok := t.(string); ok {
			kept[id] = true
		}
	}
	every := time.Duration(10) * time.Second
	if n, ok := frame["ping_seconds"].(float64); ok && n > 0 {
		every = time.Duration(n * float64(time.Second))
	}
	r.mu.Lock()
	if r.sock != s {
		r.mu.Unlock()
		return
	}
	var stopped []control
	for id, run := range r.running {
		if !kept[id] {
			r.log.Warn("The platform gave the turn away; stopping it", "turn_id", id)
			run.dropped, run.cancelled = true, true
			if run.control != nil {
				stopped = append(stopped, run.control)
			}
		}
	}
	r.welcomed = true
	var waiting []map[string]any
	for _, queued := range r.outbox {
		if run, ok := r.running[text(queued["turn_id"])]; !ok || !run.dropped {
			waiting = append(waiting, queued)
		}
	}
	r.outbox = nil
	for _, queued := range waiting {
		r.sendLocked(queued)
	}
	if r.stopPing != nil {
		r.stopPing()
	}
	ctx, cancel := context.WithCancel(s.ctx)
	r.stopPing = cancel
	r.mu.Unlock()
	go r.ping(ctx, s, every)
	for _, c := range stopped {
		c.cancel()
	}
	r.log.Info("Connected", "turns_kept", len(kept), "frames_resent", len(waiting))
}

func (r *runner) ping(ctx context.Context, s *socket, every time.Duration) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		r.mu.Lock()
		if r.sock == s {
			if err := s.write(map[string]any{"type": "ping"}); err != nil {
				r.log.Warn("Could not ping the platform", "error", err.Error())
			}
		}
		r.mu.Unlock()
	}
}

// turnSink reports a running turn on the client's socket.
type turnSink struct {
	r   *runner
	run *running
}

func (s *turnSink) sendLocked(frame map[string]any) {
	if !s.run.dropped {
		frame["turn_id"] = s.run.assign.TurnID
		s.r.sendLocked(frame)
	}
}

func (s *turnSink) started(sessionID string) {
	s.r.mu.Lock()
	defer s.r.mu.Unlock()
	s.sendLocked(map[string]any{"type": "turn.started", "session_id": sessionID})
}

func (s *turnSink) event(b body) {
	s.r.mu.Lock()
	defer s.r.mu.Unlock()
	id, _ := b["id"].(string)
	switch b["kind"] {
	case "tool.call":
		name, _ := b["name"].(string)
		s.run.open = append(s.run.open, openCall{id, name})
	case "tool.result", "tool.progress":
		if !s.run.isOpen(id) {
			// A command an earlier, stopped turn left running; that turn closed it.
			return
		}
		if b["kind"] == "tool.result" {
			s.run.close(id)
		}
	}
	s.run.seq++
	s.sendLocked(map[string]any{"type": "turn.event", "seq": s.run.seq, "event": b})
}

func (s *turnSink) approval(ask approvalAsk) {
	s.r.mu.Lock()
	defer s.r.mu.Unlock()
	s.sendLocked(map[string]any{"type": "approval.request", "request_id": ask.RequestID, "item_id": ask.ItemID,
		"kind": ask.Kind, "tool_name": ask.ToolName, "arguments": ask.Arguments, "reason": ask.Reason})
}

func (s *turnSink) steered(messageID string, accepted bool) {
	typ := "steer.rejected"
	if accepted {
		typ = "steer.accepted"
	}
	s.r.mu.Lock()
	defer s.r.mu.Unlock()
	s.sendLocked(map[string]any{"type": typ, "message_id": messageID})
}

func (s *turnSink) finished(status string, o outcome) {
	s.r.mu.Lock()
	// A stopped turn answers the calls it cut short, so its transcript closes.
	for _, c := range s.run.open {
		s.run.seq++
		s.sendLocked(map[string]any{"type": "turn.event", "seq": s.run.seq, "event": body{
			"kind": "tool.result", "id": c.id, "name": c.name, "output": stoppedToolOutput, "success": false,
		}})
	}
	s.run.open = nil
	s.r.mu.Unlock()
	go s.r.finish(s.run, status, o)
}

// finish uploads the task's files, then reports the turn's end.
func (r *runner) finish(run *running, status string, o outcome) {
	a := run.assign
	cwd, own, err := turnDir(&r.m.cfg, a)
	if err == nil && !own {
		err = uploadTaskFiles(r.m.ctx, r.m.cfg.HTTP, r.m.cfg.API, r.m.cfg.Key, a.TaskID, cwd, r.log)
	}
	if err != nil {
		r.log.Error("Uploading the task's files failed", "task_id", a.TaskID, "error", logged(err))
	}
	var response, errMsg, session any
	if o.response != nil {
		response = *o.response
	}
	if o.err != nil {
		errMsg = *o.err
	}
	if o.sessionID != "" {
		session = o.sessionID
	}
	r.mu.Lock()
	delete(r.running, a.TurnID)
	if !run.dropped {
		r.sendLocked(map[string]any{"type": "turn.finished", "turn_id": a.TurnID, "status": status,
			"response": response, "error": errMsg, "session_id": session})
	}
	r.mu.Unlock()
	r.log.Info("Turn ended", "task_id", a.TaskID, "iteration", a.Iteration, "status", status, "error", logged(deref(o.err)))
}

func (r *runner) start(a *turnAssign) {
	r.log.Info("Turn assigned", "task_id", a.TaskID, "iteration", a.Iteration, "requested_by", a.RequestedBy)
	run := &running{assign: a}
	r.mu.Lock()
	r.running[a.TurnID] = run
	r.mu.Unlock()
	s := &turnSink{r: r, run: run}
	if !r.m.cfg.AllowUnsandboxed {
		switch {
		case !sandboxed(a):
			go s.finished(statusFailed, failure(unsandboxedRefused))
			return
		case !HasJail(r.kind) && (!r.m.cfg.Personal || !RunsOnPersonal(r.kind)):
			go s.finished(statusFailed, failure(unjailedRefused))
			return
		}
	}
	switch r.kind {
	case kindClaude:
		go r.startClaude(run, s)
	case kindCodex:
		go r.startCodex(run, s)
	default:
		go r.startACP(run, s)
	}
}

func (r *runner) isCancelled(run *running) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return run.cancelled
}

// setControl hands the turn to its CLI; a turn stopped meanwhile is stopped there too.
func (r *runner) setControl(run *running, c control) {
	r.mu.Lock()
	run.control = c
	cancelled := run.cancelled
	r.mu.Unlock()
	if cancelled {
		c.cancel()
	}
}

func (r *runner) startACP(run *running, s *turnSink) {
	a := run.assign
	r.mu.Lock()
	earlier := r.acpTurns[a.TaskID]
	r.mu.Unlock()
	// Two processes on one session would both write it.
	if earlier != nil {
		earlier.stop(cancelGrace)
	}
	if r.isCancelled(run) {
		s.finished(statusInterrupted, outcome{})
		return
	}
	command, err := acpCommand(r.kind, r.m.cfg.ACPCommand)
	if err != nil {
		s.finished(statusFailed, failure(err.Error()))
		return
	}
	t, err := startACPTurn(&r.m.cfg, r.m.relay.url(a.TaskID), a, s, command, r.log)
	if err != nil {
		s.finished(statusFailed, failure(err.Error()))
		return
	}
	r.mu.Lock()
	r.acpTurns[a.TaskID] = t
	r.mu.Unlock()
	r.setControl(run, t)
	go func() {
		<-t.proc.exited
		r.mu.Lock()
		if r.acpTurns[a.TaskID] == t {
			delete(r.acpTurns, a.TaskID)
		}
		r.mu.Unlock()
	}()
}

func (r *runner) startClaude(run *running, s *turnSink) {
	a := run.assign
	r.mu.Lock()
	earlier := r.claudeTurns[a.TaskID]
	r.mu.Unlock()
	// Two processes resuming one session would both write it.
	if earlier != nil {
		earlier.stop(cancelGrace)
	}
	if r.isCancelled(run) {
		s.finished(statusInterrupted, outcome{})
		return
	}
	t, err := startClaudeTurn(&r.m.cfg, r.m.relay.url(a.TaskID), a, s, r.log)
	if err != nil {
		s.finished(statusFailed, failure(err.Error()))
		return
	}
	r.mu.Lock()
	r.claudeTurns[a.TaskID] = t
	r.mu.Unlock()
	r.setControl(run, t)
	go func() {
		<-t.proc.exited
		r.mu.Lock()
		if r.claudeTurns[a.TaskID] == t {
			delete(r.claudeTurns, a.TaskID)
		}
		r.mu.Unlock()
	}()
}

func (r *runner) startCodex(run *running, s *turnSink) {
	a := run.assign
	if sandboxed(a) && !r.m.cfg.Personal {
		req, err := codexRequirements(r.m.requirementsFile)
		if err != nil {
			s.finished(statusFailed, failure(err.Error()))
			return
		}
		if !managesNetwork(req) {
			s.finished(statusFailed, failure(requirementsMissing))
			return
		}
	}
	home, config, err := profileHome(&r.m.cfg, kindCodex, a)
	if err != nil {
		s.finished(statusFailed, failure(err.Error()))
		return
	}
	r.mu.Lock()
	server := r.codexServers[home]
	if server != nil && server.config != config {
		r.log.Info("The client's sandbox or allowed domains changed; restarting the person's CLI", "requested_by", a.RequestedBy)
		server.retire()
		server = nil
	}
	if server == nil {
		var started *codexServer
		started, err = startCodexServer(home, config, r.log, func() {
			r.mu.Lock()
			if r.codexServers[home] == started {
				delete(r.codexServers, home)
			}
			r.mu.Unlock()
		})
		if err != nil {
			r.mu.Unlock()
			s.finished(statusFailed, failure(err.Error()))
			return
		}
		server = started
		r.codexServers[home] = server
	}
	t := newCodexTurn(server, a, s)
	r.mu.Unlock()
	r.setControl(run, t)
	<-server.ready
	if server.readyErr != nil {
		t.end(statusFailed, failure(server.readyErr.Error()))
		return
	}
	if err := t.start(&r.m.cfg, r.m.relay.url(a.TaskID)); err != nil {
		t.end(statusFailed, failure(err.Error()))
	}
}

// stopAll stops every CLI of the client's turns.
func (r *runner) stopAll() {
	r.mu.Lock()
	var procs []*proc
	for _, s := range r.codexServers {
		procs = append(procs, s.proc)
	}
	for _, t := range r.claudeTurns {
		procs = append(procs, t.proc)
	}
	for _, t := range r.acpTurns {
		procs = append(procs, t.proc)
	}
	r.mu.Unlock()
	for _, p := range procs {
		p.terminate(r.log)
	}
}
