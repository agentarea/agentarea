package harness

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"time"
)

type rpcReply struct {
	result json.RawMessage
	err    error
}

// rpcPeer is a newline-delimited JSON-RPC peer over a CLI's stdio, as
// `codex app-server` and ACP agents speak it. Its handlers run on the
// goroutine reading the CLI, one message at a time.
type rpcPeer struct {
	w       io.Writer
	name    string
	timeout time.Duration
	// tagged tags every message `"jsonrpc": "2.0"`; ACP agents drop one without it, Codex needs none.
	tagged         bool
	log            *slog.Logger
	onNotification func(method string, params map[string]any)
	onRequest      func(id json.RawMessage, method string, params map[string]any)

	wmu     sync.Mutex
	mu      sync.Mutex
	next    int64
	failed  error
	waiting map[int64]chan rpcReply
}

func newPeer(w io.Writer, name string, tagged bool, log *slog.Logger,
	onNotification func(string, map[string]any), onRequest func(json.RawMessage, string, map[string]any),
) *rpcPeer {
	return &rpcPeer{
		w: w, name: name, timeout: requestTimeout, tagged: tagged, log: log,
		onNotification: onNotification, onRequest: onRequest, waiting: map[int64]chan rpcReply{},
	}
}

// request sends a request and waits for its answer; timeout 0 waits as long as it takes, as a whole turn does.
func (p *rpcPeer) request(method string, params any, timeout time.Duration) (json.RawMessage, error) {
	p.mu.Lock()
	if p.failed != nil {
		err := p.failed
		p.mu.Unlock()
		return nil, err
	}
	p.next++
	id := p.next
	ch := make(chan rpcReply, 1)
	p.waiting[id] = ch
	p.mu.Unlock()
	if err := p.write(map[string]any{"id": id, "method": method, "params": params}); err != nil {
		p.forget(id)
		return nil, err
	}
	var expired <-chan time.Time
	if timeout > 0 {
		t := time.NewTimer(timeout)
		defer t.Stop()
		expired = t.C
	}
	select {
	case r := <-ch:
		return r.result, r.err
	case <-expired:
		p.forget(id)
		return nil, fmt.Errorf("%s did not answer %s in %d ms", p.name, method, timeout.Milliseconds())
	}
}

func (p *rpcPeer) forget(id int64) {
	p.mu.Lock()
	delete(p.waiting, id)
	p.mu.Unlock()
}

func (p *rpcPeer) notify(method string, params any) {
	m := map[string]any{"method": method}
	if params != nil {
		m["params"] = params
	}
	p.send(m)
}

func (p *rpcPeer) respond(id json.RawMessage, result any) {
	p.send(map[string]any{"id": id, "result": result})
}

func (p *rpcPeer) respondError(id json.RawMessage, message string) {
	p.send(map[string]any{"id": id, "error": map[string]any{"code": -32601, "message": message}})
}

// failAll fails every waiting request, and every later one, with err.
func (p *rpcPeer) failAll(err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.failed = err
	for id, ch := range p.waiting {
		ch <- rpcReply{err: err}
		delete(p.waiting, id)
	}
}

func (p *rpcPeer) send(m map[string]any) {
	if err := p.write(m); err != nil {
		p.log.Warn("Writing to the CLI failed", "cli", p.name, "error", err.Error())
	}
}

func (p *rpcPeer) write(m map[string]any) error {
	if p.tagged {
		m["jsonrpc"] = "2.0"
	}
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	p.wmu.Lock()
	defer p.wmu.Unlock()
	_, err = p.w.Write(append(b, '\n'))
	return err
}

type rpcMessage struct {
	ID     json.RawMessage `json:"id"`
	Method *string         `json:"method"`
	Params json.RawMessage `json:"params"`
	Result json.RawMessage `json:"result"`
	Error  json.RawMessage `json:"error"`
}

func (p *rpcPeer) receive(line []byte) {
	var m rpcMessage
	if err := json.Unmarshal(line, &m); err != nil {
		p.log.Info("The CLI said something else than JSON-RPC", "cli", p.name, "line", logged(string(line)))
		return
	}
	// A request of the CLI's own carries a method; its ids overlap ours.
	if m.Method != nil && len(m.ID) > 0 {
		p.onRequest(m.ID, *m.Method, decodeObject(m.Params))
		return
	}
	if m.Method != nil {
		p.onNotification(*m.Method, decodeObject(m.Params))
		return
	}
	var id int64
	if json.Unmarshal(m.ID, &id) != nil {
		return
	}
	p.mu.Lock()
	ch, ok := p.waiting[id]
	delete(p.waiting, id)
	p.mu.Unlock()
	if !ok {
		return
	}
	var e any
	if len(m.Error) > 0 && json.Unmarshal(m.Error, &e) == nil && e != nil {
		msg := text(obj(e)["message"])
		if _, has := obj(e)["message"]; !has {
			msg = p.name + " error"
		}
		ch <- rpcReply{err: errors.New(msg)}
		return
	}
	ch <- rpcReply{result: m.Result}
}

// rpcID is an id of the CLI's own request as the platform names it.
func rpcID(id json.RawMessage) string {
	var s string
	if json.Unmarshal(id, &s) == nil {
		return s
	}
	return string(id)
}
