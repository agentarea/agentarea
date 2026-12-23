package replies_test

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/events"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	runsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/replies"
)

func intp(n int) *int { return &n }

func TestTargetsOfATask(t *testing.T) {
	ts, malformed := replies.Targets(runsapi.OutcomeTask{
		Parameters: map[string]any{"delivery_address": map[string]any{"type": "slack", "sender": "http"}},
		Metadata: map[string]any{"task_webhook": map[string]any{"url": "https://x.test/hook", "signed": true},
			"end_user_id": "eu1", "app_metadata": map[string]any{"k": "v"}},
	})
	if len(malformed) != 0 || len(ts) != 2 {
		t.Fatalf("targets = %+v malformed = %v", ts, malformed)
	}
	if ts[0].Key != replies.AddressTarget || ts[0].Sender != "http" || ts[0].Presentation != replies.Concise {
		t.Fatalf("address = %+v", ts[0])
	}
	w := ts[1]
	if w.Key != replies.TaskWebhookTarget || w.Presentation != replies.Silent || w.Config["signed"] != true ||
		w.Config["url"] != "https://x.test/hook" || w.Data["end_user_id"] != "eu1" {
		t.Fatalf("webhook = %+v", w)
	}
	ts, malformed = replies.Targets(runsapi.OutcomeTask{Parameters: map[string]any{"delivery_address": map[string]any{"type": "slack"}}})
	if len(ts) != 0 || len(malformed) != 1 {
		t.Fatalf("a delivery address without sender = %+v %v", ts, malformed)
	}
}

func TestVisibility(t *testing.T) {
	for _, c := range []struct {
		event, presentation string
		want                bool
	}{
		{"task.completed", replies.Silent, true},
		{"workflow.task.failed", replies.Silent, true},
		{"approval.requested", replies.Silent, false},
		{"approval.requested", replies.Summary, true},
		{"tool.call", replies.Concise, true},
		{"tool.call", replies.Summary, false},
		{"llm.call.completed", replies.Concise, true},
		{"llm.call.completed", replies.Summary, false},
		{"llm.call.chunk", replies.Concise, false},
		{"llm.call.chunk", replies.Verbose, true},
		{"task.progress", replies.Verbose, false},
	} {
		if got := replies.Visible(c.event, c.presentation); got != c.want {
			t.Errorf("Visible(%s, %s) = %v", c.event, c.presentation, got)
		}
	}
}

func TestFormatEvent(t *testing.T) {
	slack, _ := replies.MarkupNamed("slack")
	tg, _ := replies.MarkupNamed("telegram")
	ev := func(kind string, d map[string]any) replies.Event { return replies.Event{Type: kind, Data: d} }
	calls := func(name string) []any {
		return []any{map[string]any{"id": "c1", "type": "function", "function": map[string]any{"name": name, "arguments": "{}"}}}
	}
	for _, c := range []struct {
		m    replies.Markup
		e    replies.Event
		pres string
		want string
	}{
		{slack, ev("task.completed", map[string]any{"result": "", "final_response": "hi"}), replies.Concise, "hi"},
		{slack, ev("task.failed", map[string]any{"error": "boom"}), replies.Concise, ":x: *Failed* — boom"},
		// error: null reads as missing, as a reply that says "None" is no answer.
		{slack, ev("task.failed", map[string]any{"error": nil}), replies.Concise, ":x: *Failed* — Unknown error"},
		{slack, ev("task.failed", map[string]any{"error": "The acceptance check did not pass: margin under 20%", "failure_reason": "acceptance_failed"}),
			replies.Concise, ":x: *Failed* — The result is not ready yet."},
		{slack, ev("approval.decided", map[string]any{"approved": false, "comment": "no"}), replies.Concise, ":no_entry_sign: *Denied* — no"},
		{slack, ev("tool.call", map[string]any{"tool_name": "shell"}), replies.Concise, ":hourglass_flowing_sand: Shell…"},
		{slack, ev("tool.call", map[string]any{"tool_name": "mcp__aa_crm__search_deals"}), replies.Concise, ":hourglass_flowing_sand: aa crm: search deals…"},
		{slack, ev("tool.call", map[string]any{"tool_name": "mcp__crm__search", "title": "Поиск в CRM"}), replies.Concise, ":hourglass_flowing_sand: Поиск в CRM…"},
		{slack, ev("llm.call.completed", map[string]any{"content": "Смотрю **сделки** без\nследующего шага.\n\nПотом задачи.", "tool_calls": calls("mcp__crm__search")}),
			replies.Concise, ":hourglass_flowing_sand: Смотрю *сделки* без следующего шага."},
		{slack, ev("llm.call.completed", map[string]any{"content": "Готово", "tool_calls": calls("completion")}), replies.Concise, ""},
		{slack, ev("llm.call.completed", map[string]any{"content": "Вот ответ", "tool_calls": []any{}}), replies.Concise, ""},
		{slack, ev("tool.call", map[string]any{"tool_name": "shell"}), replies.Verbose, ":information_source: tool.call"},
		{tg, ev("task.completed", map[string]any{"result": "1.5 (ok)!"}), replies.Concise, `1\.5 \(ok\)\!`},
		{slack, ev("delegation.started", map[string]any{"target_agent_name": "Codex", "tool_name": "delegate_codex"}), replies.Concise, ":robot_face: Delegating to _Codex_"},
		{slack, ev("delegation.started", map[string]any{"target_agent_name": "aadocs-ceo", "remote": true}), replies.Concise, ":robot_face: Asking _aadocs-ceo_"},
		{slack, ev("delegation.started", map[string]any{"target_agent_name": nil, "remote": true, "tool_name": "ask_ceo"}), replies.Concise, ":robot_face: Asking _ask_ceo_"},
		{slack, ev("delegation.completed", map[string]any{"target_agent_name": "Codex"}), replies.Concise, ":robot_face: Received from _Codex_"},
		{slack, ev("delegation.started", map[string]any{}), replies.Concise, ":robot_face: Delegating to _sub-agent_"},
	} {
		if got := replies.FormatEvent(c.m, c.e, c.pres); got != c.want {
			t.Errorf("%s %v = %q want %q", c.e.Type, c.e.Data, got, c.want)
		}
	}
	if _, err := replies.MarkupNamed("html"); !replies.IsFatal(err) {
		t.Fatalf("unknown markup = %v", err)
	}
}

func TestLimitedNeverEndsOnALoneEscape(t *testing.T) {
	tg, _ := replies.MarkupNamed("telegram")
	suffix := "\n\n_\\(truncated\\)_"
	limit := len([]rune(suffix)) + 4
	got := replies.Limited(tg, `abc\.defghijklmnopqrstuvwxyz`, intp(limit))
	if got != "abc"+suffix {
		t.Fatalf("cut = %q", got)
	}
	got = replies.Limited(tg, `ab\\cdefghijklmnopqrstuvwxyz`, intp(limit))
	if got != `ab\\`+suffix {
		t.Fatalf("an escaped backslash was split: %q", got)
	}
	plain, _ := replies.MarkupNamed("plain")
	if got := replies.Limited(plain, "short", intp(100)); got != "short" {
		t.Fatalf("uncut = %q", got)
	}
	if got := replies.Limited(plain, "abcdefghijklmnopqrstuvwxyz", intp(20)); got != "abcdefg\n\n(truncated)" {
		t.Fatalf("plain cut = %q", got)
	}
}

func TestTaskWebhookBody(t *testing.T) {
	body, err := replies.TaskWebhookBody(replies.Event{Type: "task.completed", ID: "ev1", TaskID: "t1", Timestamp: "2026-11-15T10:00:00",
		Data: map[string]any{"agent_id": "a1", "result": "done <ok>", "total_cost": "0.1", "tokens_used": 12, "app_metadata": map[string]any{"k": "v"}}})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"version":"1","type":"task.completed","event_id":"ev1","task_id":"t1","agent_id":"a1","execution_id":null,` +
		`"status":"completed","execution_status":null,"end_user_id":null,"metadata":{"k":"v"},"total_cost":"0.1","tokens_used":12,` +
		`"result":"done <ok>","error":null,"failure_reason":null,"timestamp":"2026-11-15T10:00:00"}`
	if string(body) != want {
		t.Fatalf("body =\n%s\nwant\n%s", body, want)
	}
	if body, _ := replies.TaskWebhookBody(replies.Event{Type: "tool.call"}); body != nil {
		t.Fatalf("a non-terminal event has a body: %s", body)
	}
}

func TestTaskWebhookTargetCarriesTheEventsItSubscribedTo(t *testing.T) {
	task := func(webhook map[string]any) runsapi.OutcomeTask {
		return runsapi.OutcomeTask{Metadata: map[string]any{"task_webhook": webhook}}
	}
	ts, malformed := replies.Targets(task(map[string]any{"url": "https://x.test/hook", "events": []any{"delegation.completed", "task.failed"}}))
	if len(malformed) != 0 || len(ts) != 1 {
		t.Fatalf("targets = %+v malformed = %v", ts, malformed)
	}
	for kind, want := range map[string]bool{"delegation.completed": true, "task.failed": true, "workflow.task.failed": true,
		"task.completed": false, "delegation.started": false, "tool.call": false} {
		if got := ts[0].Shows(kind); got != want {
			t.Errorf("a webhook subscribed to delegation.completed and task.failed shows %s = %v", kind, got)
		}
	}
	ts, _ = replies.Targets(task(map[string]any{"url": "https://x.test/hook"}))
	for kind, want := range map[string]bool{"task.completed": true, "task.failed": true, "task.cancelled": true, "delegation.completed": false} {
		if got := ts[0].Shows(kind); got != want {
			t.Errorf("a webhook with no events shows %s = %v", kind, got)
		}
	}
	for _, bad := range []any{"task.completed", []any{}, []any{"task.completed", 1}} {
		ts, malformed = replies.Targets(task(map[string]any{"url": "https://x.test/hook", "events": bad}))
		if len(ts) != 0 || len(malformed) != 1 {
			t.Errorf("events %v: targets = %+v malformed = %v", bad, ts, malformed)
		}
	}
}

func TestTaskWebhookWrapsANonTerminalEventInTheEnvelope(t *testing.T) {
	data := map[string]any{"task_id": "t1", "agent_id": "a1", "execution_id": "x1", "child_task_id": "c1", "success": true, "child_cost": 0.25}
	sent := map[string]any{"end_user_id": "eu1", "app_metadata": map[string]any{"k": "v"}}
	for k, v := range data {
		sent[k] = v
	}
	seq := int64(7)
	got, err := replies.TaskWebhook{}.Format(replies.Send{
		Event: replies.Event{Type: "workflow.delegation.completed", ID: "ev1", TaskID: "t1", Timestamp: "2026-11-15T10:00:00", Seq: &seq, Data: sent},
		Target: replies.Target{Key: replies.TaskWebhookTarget,
			Data: map[string]any{"end_user_id": "eu1", "app_metadata": map[string]any{"k": "v"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"version":"1","type":"delegation.completed","event_id":"ev1","task_id":"t1","agent_id":"a1","execution_id":"x1",` +
		`"end_user_id":"eu1","metadata":{"k":"v"},"seq":7,"timestamp":"2026-11-15T10:00:00",` +
		`"data":{"agent_id":"a1","child_cost":0.25,"child_task_id":"c1","execution_id":"x1","success":true,"task_id":"t1"}}`
	if got != want {
		t.Fatalf("body =\n%s\nwant\n%s", got, want)
	}
	terminal := replies.Event{Type: "task.completed", ID: "ev2", TaskID: "t1", Data: map[string]any{"result": "done"}}
	body, _ := replies.TaskWebhookBody(terminal)
	if got, err := (replies.TaskWebhook{}).Format(replies.Send{Event: terminal}); err != nil || got != string(body) || strings.Contains(got, `"data"`) {
		t.Fatalf("a terminal event = %s, %v", got, err)
	}
}

type hook struct {
	mu      sync.Mutex
	status  int
	headers []http.Header
	bodies  []string
}

func (h *hook) server(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		h.mu.Lock()
		h.headers = append(h.headers, r.Header.Clone())
		h.bodies = append(h.bodies, string(b))
		status := h.status
		h.mu.Unlock()
		if status == 0 {
			status = http.StatusNoContent
		}
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func webhookSend(url string, signed bool) replies.Send {
	return replies.Send{
		Event:  replies.Event{Type: "task.completed", ID: "ev1", TaskID: "t1"},
		Target: replies.Target{Key: replies.TaskWebhookTarget, Config: map[string]any{"url": url, "signed": signed}},
	}
}

func TestTaskWebhookSignsAndPosts(t *testing.T) {
	h := &hook{}
	srv := h.server(t)
	at := time.Unix(1_700_000_000, 0)
	var asked string
	w := replies.TaskWebhook{Client: srv.Client(), Now: func() time.Time { return at },
		Secret: func(_ context.Context, _ scope.Workspace, owner, name string) (string, bool, error) {
			asked = owner + "/" + name
			return "s3cret", true, nil
		}}
	s := webhookSend(srv.URL, true)
	s.Owner = "u1"
	if err := w.Send(context.Background(), s, `{"a":1}`); err != nil {
		t.Fatal(err)
	}
	got := h.headers[0]
	if asked != "u1/task_webhook:t1" || got.Get(replies.SignatureHeader) != replies.Sign("s3cret", []byte(`{"a":1}`), at.Unix()) ||
		got.Get(replies.EventHeader) != "task.completed" || got.Get(replies.DeliveryHeader) != "ev1" || h.bodies[0] != `{"a":1}` {
		t.Fatalf("asked %s headers %v body %q", asked, got, h.bodies[0])
	}
	if sig := replies.Sign("k", []byte("b"), 5); !strings.HasPrefix(sig, "t=5,v1=") || len(sig) != len("t=5,v1=")+64 {
		t.Fatalf("signature = %q", sig)
	}
}

func TestTaskWebhookAnswers(t *testing.T) {
	h := &hook{}
	srv := h.server(t)
	w := replies.TaskWebhook{Client: srv.Client(), Secret: func(context.Context, scope.Workspace, string, string) (string, bool, error) {
		return "", false, nil
	}}
	ctx := context.Background()
	if err := w.Send(ctx, webhookSend(srv.URL, true), "{}"); err == nil || replies.IsFatal(err) || len(h.bodies) != 0 {
		t.Fatalf("a signed webhook without its secret yet = %v, posted %d", err, len(h.bodies))
	}
	if err := w.Send(ctx, webhookSend(srv.URL, false), "{}"); err != nil || h.headers[0].Get(replies.SignatureHeader) != "" {
		t.Fatalf("unsigned = %v %v", err, h.headers)
	}
	for status, fatal := range map[int]bool{500: false, 429: false, 404: true} {
		h.status = status
		err := w.Send(ctx, webhookSend(srv.URL, false), "{}")
		if err == nil || replies.IsFatal(err) != fatal {
			t.Errorf("%d = %v", status, err)
		}
	}
	if err := w.Send(ctx, webhookSend(srv.URL, false), ""); err != nil {
		t.Fatalf("no body = %v", err)
	}
}

func creds(m map[string]string) replies.Credentials {
	return func(context.Context, scope.Workspace, string, string, string) (map[string]string, error) {
		return m, nil
	}
}

func TestHTTPReplyRendersTheCatalogRequest(t *testing.T) {
	type call struct {
		auth string
		body map[string]any
	}
	var got []call
	answer := `{"ok":true}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b map[string]any
		_ = json.NewDecoder(r.Body).Decode(&b)
		got = append(got, call{auth: r.Header.Get("Authorization"), body: b})
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, answer)
	}))
	t.Cleanup(srv.Close)
	reply := &domain.Reply{Markup: "slack", Limit: intp(1000), PermanentErrors: []string{"channel_not_found"}, Request: &domain.Request{
		Method: "POST", URL: srv.URL + "/chat.postMessage", Headers: map[string]string{"Authorization": "Bearer {credentials:bot_token}"},
		JSON: map[string]any{"channel": "{target:channel}", "text": "{message}"},
	}}
	h := replies.HTTPReply{Credentials: creds(map[string]string{"bot_token": "xoxb-1"}), Client: srv.Client()}
	s := replies.Send{
		Event: replies.Event{Type: "task.completed", Data: map[string]any{"result": "hello"}},
		Target: replies.Target{Key: replies.AddressTarget, Presentation: replies.Concise, Config: map[string]any{
			"type": "slack", "credential_type": "slack", "credential_key": "k1", "target": map[string]any{"channel": "C1"}}},
		Reply: reply,
	}
	msg, err := h.Format(s)
	if err != nil || msg != "hello" {
		t.Fatalf("format = %q %v", msg, err)
	}
	if err := h.Send(context.Background(), s, msg); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].auth != "Bearer xoxb-1" || got[0].body["channel"] != "C1" || got[0].body["text"] != "hello" {
		t.Fatalf("calls = %+v", got)
	}
	answer = `{"ok":false,"error":"channel_not_found"}`
	if err := h.Send(context.Background(), s, msg); !replies.IsFatal(err) {
		t.Fatalf("a permanent error = %v", err)
	}
	answer = `{"ok":false,"error":"ratelimited"}`
	if err := h.Send(context.Background(), s, msg); err == nil || replies.IsFatal(err) {
		t.Fatalf("a 2xx refusal = %v", err)
	}
}

func TestRaiseForReply(t *testing.T) {
	resp := func(status int, ctype, body string) *http.Response {
		return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {ctype}}, Body: io.NopCloser(strings.NewReader(body))}
	}
	for _, c := range []struct {
		r         *http.Response
		ok, fatal bool
		name      string
	}{
		{resp(200, "text/plain", "ok"), true, false, "plain 200"},
		{resp(200, "application/json", `{"ok":true}`), true, false, "json ok"},
		{resp(429, "text/plain", "slow"), false, false, "429"},
		{resp(502, "text/plain", "down"), false, false, "502"},
		{resp(403, "text/plain", "no"), false, true, "403"},
	} {
		err := replies.RaiseForReply(c.r, nil)
		if (err == nil) != c.ok || (err != nil && replies.IsFatal(err) != c.fatal) {
			t.Errorf("%s = %v", c.name, err)
		}
	}
}

func TestTelegramLiveSendsThenEditsThenForgets(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	type call struct {
		method  string
		payload map[string]any
	}
	var calls []call
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p map[string]any
		_ = json.NewDecoder(r.Body).Decode(&p)
		method := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		calls = append(calls, call{method: method, payload: p})
		if !strings.HasPrefix(r.URL.Path, "/botTOKEN/") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if method == "editMessageText" && len(calls) == 2 {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"ok":false,"description":"Bad Request: message is not modified"}`)
			return
		}
		_, _ = io.WriteString(w, `{"ok":true,"result":{"message_id":77}}`)
	}))
	t.Cleanup(srv.Close)
	tg := replies.TelegramLive{Credentials: creds(map[string]string{"bot_token": "TOKEN"}), Redis: rdb, Client: srv.Client(), API: srv.URL}
	send := func(kind, msg string) error {
		return tg.Send(context.Background(), replies.Send{
			Event: replies.Event{Type: kind, TaskID: "t1"}, Reply: &domain.Reply{Markup: "telegram"},
			Target: replies.Target{Config: map[string]any{"credential_type": "telegram", "credential_key": "k",
				"target": map[string]any{"chat_id": -5, "message_id": 9}}},
		}, msg)
	}
	ctx := context.Background()
	if err := send("task.started", "Working"); err != nil {
		t.Fatal(err)
	}
	if id, _ := rdb.HGet(ctx, "tg:live:t1", "message_id").Result(); id != "77" {
		t.Fatalf("live message id = %q", id)
	}
	if err := send("tool.call", "Working"); err != nil {
		t.Fatal(err)
	}
	if err := send("tool.call", "Using shell"); err != nil {
		t.Fatal(err)
	}
	if err := send("task.completed", "Answer"); err != nil {
		t.Fatalf("not modified = %v", err)
	}
	if n, _ := rdb.Exists(ctx, "tg:live:t1").Result(); n != 0 {
		t.Fatal("the live message state outlived the task")
	}
	// A repeated line edits nothing; the edit Telegram answers "not modified" to is the answer's.
	if len(calls) != 3 || calls[0].method != "sendMessage" || calls[0].payload["reply_to_message_id"] != float64(9) ||
		calls[1].method != "editMessageText" || calls[1].payload["text"] != "Working\nUsing shell" || calls[1].payload["message_id"] != float64(77) ||
		calls[2].payload["text"] != "Answer" {
		t.Fatalf("calls = %+v", calls)
	}
	for _, c := range calls {
		if preview, _ := c.payload["link_preview_options"].(map[string]any); preview["is_disabled"] != true {
			t.Fatalf("%s shows a link preview: %+v", c.method, c.payload)
		}
	}
}

type smtpServer struct {
	mu       sync.Mutex
	authCode string
	lines    []string
	data     string
}

func (s *smtpServer) serve(t *testing.T) string {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go s.session(c)
		}
	}()
	return ln.Addr().String()
}

func (s *smtpServer) session(c net.Conn) {
	defer func() { _ = c.Close() }()
	r := bufio.NewReader(c)
	say := func(line string) { _, _ = io.WriteString(c, line+"\r\n") }
	say("220 test ESMTP")
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		s.mu.Lock()
		s.lines = append(s.lines, line)
		code := s.authCode
		s.mu.Unlock()
		switch cmd := strings.ToUpper(strings.SplitN(line, " ", 2)[0]); cmd {
		case "EHLO":
			say("250-test")
			say("250 AUTH PLAIN")
		case "AUTH":
			if code == "" {
				code = "235 ok"
			}
			say(code)
		case "MAIL", "RCPT":
			say("250 ok")
		case "DATA":
			say("354 go")
			var b strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil || l == ".\r\n" {
					break
				}
				b.WriteString(l)
			}
			s.mu.Lock()
			s.data = b.String()
			s.mu.Unlock()
			say("250 queued")
		case "QUIT":
			say("221 bye")
			return
		default:
			say("502 unknown")
		}
	}
}

func emailSend(port string) replies.Send {
	return replies.Send{
		Event: replies.Event{Type: "task.completed", Data: map[string]any{"result": "Report <ready>"}},
		Target: replies.Target{Config: map[string]any{"credential_type": "email", "credential_key": "k", "target": map[string]any{
			"to": "Ann <ann@example.test>", "subject": "Weekly", "message_id": "<m1@x>", "references": "<m0@x>"}}},
		Reply: &domain.Reply{Markup: "plain"},
	}
}

func TestEmailRepliesInThread(t *testing.T) {
	srv := &smtpServer{}
	host, port, _ := net.SplitHostPort(srv.serve(t))
	m := replies.Email{Dialer: &net.Dialer{}, Credentials: creds(map[string]string{
		"smtp_host": host, "smtp_port": port, "username": "bot", "password": "pw", "from_address": "bot@example.test"})}
	s := emailSend(port)
	msg, err := m.Format(s)
	if err != nil || !strings.Contains(msg, "Report &lt;ready&gt;") {
		t.Fatalf("format = %q %v", msg, err)
	}
	if err := m.Send(context.Background(), s, msg); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(srv.lines, "\n")
	for _, want := range []string{"AUTH PLAIN", "MAIL FROM:<bot@example.test>", "RCPT TO:<ann@example.test>"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("session lacks %q:\n%s", want, joined)
		}
	}
	for _, want := range []string{"Subject: Re: Weekly", "In-Reply-To: <m1@x>", "References: <m0@x> <m1@x>", "Report <ready>"} {
		if !strings.Contains(srv.data, want) {
			t.Fatalf("mail lacks %q:\n%s", want, srv.data)
		}
	}
	srv.authCode = "535 bad credentials"
	if err := m.Send(context.Background(), s, msg); !replies.IsFatal(err) {
		t.Fatalf("a refused login = %v", err)
	}
}

// A port that is no number is final: retrying cannot make it one (email.py int() raised ValueError, retried).
func TestEmailPortThatIsNoNumberIsFatal(t *testing.T) {
	m := replies.Email{Dialer: &net.Dialer{}, Credentials: creds(map[string]string{"smtp_host": "127.0.0.1", "smtp_port": "smtp"})}
	if err := m.Send(context.Background(), emailSend(""), "<p>x</p>"); !replies.IsFatal(err) {
		t.Fatalf("err = %v", err)
	}
}

func TestReplyHeaders(t *testing.T) {
	if got := replies.ReplySubject("re: Hi"); got != "re: Hi" {
		t.Fatal(got)
	}
	if got := replies.ReplySubject("  a\n b "); got != "Re: a b" {
		t.Fatal(got)
	}
	if got := replies.ReplyAddress("Bob <bob@x.test>, c@y.test"); got != "bob@x.test" {
		t.Fatal(got)
	}
	if got := replies.ReplyReferences([]any{"<a>", "<b>"}, "<b>"); len(got) != 2 {
		t.Fatal(got)
	}
	if _, err := replies.BuildReply("a@x", "b@y\r\nBcc: c@z", "s", "", nil, "m"); !replies.IsFatal(err) {
		t.Fatalf("a header injection = %v", err)
	}
}

func TestTelegramLiveIgnoresProgressAfterTheEndAndSerializesSends(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	var mu sync.Mutex
	var methods []string
	inflight, overlapped := 0, false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		inflight++
		overlapped = overlapped || inflight > 1
		methods = append(methods, r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:])
		mu.Unlock()
		time.Sleep(30 * time.Millisecond)
		mu.Lock()
		inflight--
		mu.Unlock()
		_, _ = io.WriteString(w, `{"ok":true,"result":{"message_id":77}}`)
	}))
	t.Cleanup(srv.Close)
	tg := replies.TelegramLive{Credentials: creds(map[string]string{"bot_token": "TOKEN"}), Redis: rdb, Client: srv.Client(), API: srv.URL}
	send := func(kind, msg string) error {
		return tg.Send(context.Background(), replies.Send{
			Event: replies.Event{Type: kind, TaskID: "t1"}, Reply: &domain.Reply{Markup: "telegram"},
			Target: replies.Target{Config: map[string]any{"credential_type": "telegram", "credential_key": "k",
				"target": map[string]any{"chat_id": 5}}},
		}, msg)
	}
	var wg sync.WaitGroup
	for _, kind := range []string{"task.started", "tool.call", "tool.call"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := send(kind, "Working "+kind); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if overlapped {
		t.Fatal("two sends of one task ran at once")
	}
	if err := send("task.completed", "Answer"); err != nil {
		t.Fatal(err)
	}
	before := len(methods)
	if err := send("tool.call", "late retry"); err != nil {
		t.Fatal(err)
	}
	if len(methods) != before {
		t.Fatalf("a progress update after the end called Telegram: %v", methods[before:])
	}
	if n := strings.Count(strings.Join(methods, ","), "sendMessage"); n != 1 {
		t.Fatalf("%d messages posted: %v", n, methods)
	}
}

func TestTelegramLiveAnswersEachTurnOfASession(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	var methods []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		methods = append(methods, r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:])
		_, _ = io.WriteString(w, `{"ok":true,"result":{"message_id":77}}`)
	}))
	t.Cleanup(srv.Close)
	tg := replies.TelegramLive{Credentials: creds(map[string]string{"bot_token": "TOKEN"}), Redis: rdb, Client: srv.Client(), API: srv.URL}
	send := func(kind, at, msg string) {
		t.Helper()
		err := tg.Send(context.Background(), replies.Send{
			Event: replies.Event{Type: kind, TaskID: "t1", Timestamp: at}, Reply: &domain.Reply{Markup: "telegram"},
			Target: replies.Target{Config: map[string]any{"credential_type": "telegram", "credential_key": "k",
				"target": map[string]any{"chat_id": 5}}},
		}, msg)
		if err != nil {
			t.Fatal(err)
		}
	}
	send("task.completed", "2026-11-23T14:56:13Z", "First answer")
	send("tool.call", "2026-11-23T14:56:12Z", "late progress of the first turn")
	if n := strings.Count(strings.Join(methods, ","), "sendMessage"); n != 1 {
		t.Fatalf("late progress of a finished turn posted: %v", methods)
	}
	send("task.completed", "2026-11-23T14:57:28Z", "Second answer")
	if n := strings.Count(strings.Join(methods, ","), "sendMessage"); n != 2 {
		t.Fatalf("the next turn of the session was not posted: %v", methods)
	}
}

// telegramChat runs task deliveries into a fake Bot API and records what each sendMessage quoted.
type telegramChat struct {
	mu     sync.Mutex
	quoted []any
}

func (c *telegramChat) server(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p map[string]any
		_ = json.NewDecoder(r.Body).Decode(&p)
		if strings.HasSuffix(r.URL.Path, "/sendMessage") {
			c.mu.Lock()
			c.quoted = append(c.quoted, p["reply_to_message_id"])
			c.mu.Unlock()
		}
		_, _ = io.WriteString(w, `{"ok":true,"result":{"message_id":77}}`)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func telegramAddress(chatID, messageID int) map[string]any {
	return map[string]any{"type": "telegram", "sender": "telegram_live", "credential_type": "telegram", "credential_key": "k",
		"target": map[string]any{"chat_id": chatID, "message_id": messageID}}
}

func TestTelegramLiveAnswersAFollowUpAtTheMessageThatStartedItsTurn(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	chat := &telegramChat{}
	srv := chat.server(t)
	ws, task := uuid.NewString(), uuid.NewString()
	turns := replies.Turns{Redis: rdb}
	x, err := replies.New(replies.Deps{
		Broker: &broker{}, Dedup: &dedup{keys: map[string]bool{}}, Consumer: "c1", Turns: turns,
		Log:   slog.New(slog.NewTextHandler(io.Discard, nil)),
		Tasks: tasks{task: {ID: task, Owner: "u1", Parameters: map[string]any{"delivery_address": telegramAddress(-100, 1)}}},
		Replies: func(context.Context, string) (*domain.Reply, bool, error) {
			return &domain.Reply{Markup: "telegram"}, true, nil
		},
		Senders: map[string]replies.Sender{"telegram_live": replies.TelegramLive{
			Credentials: creds(map[string]string{"bot_token": "TOKEN"}), Redis: rdb, Client: srv.Client(), API: srv.URL}},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	answer := func(at time.Time) {
		t.Helper()
		fields, err := events.Encode(events.IntegrationEvent{ID: uuid.NewString(), Type: "task.completed", Source: "runs", Time: at,
			Subject: task, Data: map[string]any{"task_id": task, "result": "Answer"}, Extensions: map[string]string{"workspace": ws}})
		if err != nil {
			t.Fatal(err)
		}
		if err := x.Handle(ctx, events.Message{ID: uuid.NewString(), Fields: fields, DeliveryCount: 1}); err != nil {
			t.Fatal(err)
		}
	}
	first := time.Date(2026, 11, 23, 14, 56, 13, 0, time.UTC)
	answer(first)
	if err := turns.Begin(ctx, task, telegramAddress(-100, 2)); err != nil {
		t.Fatal(err)
	}
	answer(first.Add(time.Minute))
	if err := turns.Begin(ctx, task, telegramAddress(-100, 3)); err != nil {
		t.Fatal(err)
	}
	answer(first.Add(2 * time.Minute))
	if len(chat.quoted) != 3 || chat.quoted[0] != float64(1) || chat.quoted[1] != float64(2) || chat.quoted[2] != float64(3) {
		t.Fatalf("the answers quoted %v, not the message of each turn", chat.quoted)
	}
}

func TestTelegramLiveQuotesTheMessageItAnswers(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	chat := &telegramChat{}
	srv := chat.server(t)
	tg := replies.TelegramLive{Credentials: creds(map[string]string{"bot_token": "TOKEN"}), Redis: rdb, Client: srv.Client(), API: srv.URL}
	for i, chatID := range []int{5, -100} {
		err := tg.Send(context.Background(), replies.Send{
			Event: replies.Event{Type: "task.completed", TaskID: uuid.NewString()}, Reply: &domain.Reply{Markup: "telegram"},
			Target: replies.Target{Config: telegramAddress(chatID, 9+i)},
		}, "Answer")
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(chat.quoted) != 2 || chat.quoted[0] != float64(9) || chat.quoted[1] != float64(10) {
		t.Fatalf("quoted %v: a private chat and a group both quote the message answered", chat.quoted)
	}
}

func TestAChatWithLiveRepliesEditsOneMessageThroughATurn(t *testing.T) {
	type call struct {
		path string
		body map[string]any
	}
	var mu sync.Mutex
	var got []call
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		got = append(got, call{r.URL.Path, body})
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true,"channel":"C1","ts":"111.222"}`)
	}))
	defer srv.Close()
	auth := map[string]string{"Authorization": "Bearer {credentials.bot_token}"}
	reply := &domain.Reply{Sender: "http", Markup: "slack", Limit: intp(3000), PermanentErrors: []string{"channel_not_found"},
		Request: &domain.Request{Method: "POST", URL: srv.URL + "/chat.postMessage", Headers: auth,
			JSON: map[string]any{"channel": "{target:channel}", "thread_ts": "{target:thread_ts}", "text": "{message}"}},
		Live: &domain.Live{ID: "{answer:ts}", Edit: &domain.Request{Method: "POST", URL: srv.URL + "/chat.update", Headers: auth,
			JSON: map[string]any{"channel": "{target:channel}", "ts": "{live:id}", "text": "{message}"}}},
	}
	rdb := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
	h := replies.HTTPReply{Credentials: creds(map[string]string{"bot_token": "xoxb-1"}), Client: srv.Client(), Redis: rdb}
	send := func(kind string, at string, data map[string]any) {
		t.Helper()
		s := replies.Send{
			Event: replies.Event{Type: kind, TaskID: "task-1", Timestamp: at, Data: data},
			Target: replies.Target{Key: replies.AddressTarget, Presentation: replies.Concise, Config: map[string]any{
				"type": "slack", "credential_type": "slack", "credential_key": "k1",
				"target": map[string]any{"channel": "C1", "thread_ts": "100.1"}}},
			Reply: reply,
		}
		msg, err := h.Format(s)
		if err != nil {
			t.Fatal(err)
		}
		if err := h.Send(context.Background(), s, msg); err != nil {
			t.Fatal(err)
		}
	}
	send("task.started", "2026-12-07T10:00:00Z", nil)
	send("tool.call", "2026-12-07T10:00:01Z", map[string]any{"tool_name": "shell"})
	send("tool.call", "2026-12-07T10:00:02Z", map[string]any{"tool_name": "shell"})
	// What the agent says replaces the tool's name, and the calls it said it for change nothing.
	send("llm.call.completed", "2026-12-07T10:00:02Z", map[string]any{"iteration": 2, "content": "Counting the files",
		"tool_calls": []any{map[string]any{"function": map[string]any{"name": "shell"}}}})
	send("tool.call", "2026-12-07T10:00:02Z", map[string]any{"iteration": 2, "tool_name": "shell"})
	// A question to a person stays while the work goes on.
	send("approval.requested", "2026-12-07T10:00:02Z", map[string]any{"question": "Delete?"})
	send("tool.call", "2026-12-07T10:00:02Z", map[string]any{"iteration": 3, "tool_name": "read_file"})
	send("task.completed", "2026-12-07T10:00:03Z", map[string]any{"result": "Done: **3** files"})
	// The completed turn's late retry is dropped; the session's next turn gets a message of its own.
	send("task.completed", "2026-12-07T10:00:03Z", map[string]any{"result": "Done: **3** files"})
	send("task.started", "2026-12-07T10:05:00Z", nil)

	paths := make([]string, len(got))
	for i, c := range got {
		paths[i] = c.path
	}
	want := []string{"/chat.postMessage", "/chat.update", "/chat.update", "/chat.update", "/chat.update", "/chat.update", "/chat.postMessage"}
	if strings.Join(paths, " ") != strings.Join(want, " ") {
		t.Fatalf("calls = %v want %v", paths, want)
	}
	if got[0].body["thread_ts"] != "100.1" || got[0].body["text"] != ":hourglass_flowing_sand: Working on it..." {
		t.Fatalf("post = %+v", got[0].body)
	}
	if got[1].body["ts"] != "111.222" || got[1].body["text"] != ":hourglass_flowing_sand: Shell…" {
		t.Fatalf("progress edit = %+v", got[1].body)
	}
	if got[2].body["text"] != ":hourglass_flowing_sand: Counting the files" {
		t.Fatalf("said = %+v", got[2].body)
	}
	if asked := ":question: *Needs your input:*\n> Delete?"; got[3].body["text"] != asked ||
		got[4].body["text"] != asked+"\n:hourglass_flowing_sand: Read file…" {
		t.Fatalf("a question = %+v, then %+v", got[3].body, got[4].body)
	}
	if got[5].body["ts"] != "111.222" || got[5].body["text"] != "Done: *3* files" {
		t.Fatalf("answer edit = %+v", got[5].body)
	}
}

func TestALiveMessageSomeoneDeletedIsPostedAgain(t *testing.T) {
	var mu sync.Mutex
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/chat.update" {
			_, _ = io.WriteString(w, `{"ok":false,"error":"message_not_found"}`)
			return
		}
		_, _ = io.WriteString(w, `{"ok":true,"ts":"222.333"}`)
	}))
	defer srv.Close()
	reply := &domain.Reply{Sender: "http", Markup: "slack",
		Request: &domain.Request{Method: "POST", URL: srv.URL + "/chat.postMessage", JSON: map[string]any{"text": "{message}"}},
		Live: &domain.Live{ID: "{answer:ts}", Gone: []string{"message_not_found"},
			Edit: &domain.Request{Method: "POST", URL: srv.URL + "/chat.update", JSON: map[string]any{"ts": "{live:id}", "text": "{message}"}}},
	}
	rdb := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
	h := replies.HTTPReply{Credentials: creds(map[string]string{}), Client: srv.Client(), Redis: rdb}
	for i, kind := range []string{"task.started", "task.completed"} {
		s := replies.Send{
			Event: replies.Event{Type: kind, TaskID: "task-2", Timestamp: "2026-12-07T10:00:0" + string(rune('0'+i)) + "Z",
				Data: map[string]any{"result": "the answer"}},
			Target: replies.Target{Key: replies.AddressTarget, Presentation: replies.Concise, Config: map[string]any{
				"type": "slack", "credential_type": "slack", "credential_key": "k1", "target": map[string]any{}}},
			Reply: reply,
		}
		msg, err := h.Format(s)
		if err != nil {
			t.Fatal(err)
		}
		if err := h.Send(context.Background(), s, msg); err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
	}
	if strings.Join(paths, " ") != "/chat.postMessage /chat.update /chat.postMessage" {
		t.Fatalf("calls = %v", paths)
	}
}

func TestAChannelIsNotToldWhatAnAcceptanceCheckFound(t *testing.T) {
	for _, reason := range []string{"acceptance_failed", "acceptance_unavailable"} {
		e := replies.Event{Type: "task.failed", Data: map[string]any{"error": "internal: margin under 20%", "blocked_reason": "internal: margin under 20%",
			"failure_reason": reason, "final_response": "Unaccepted draft"}}
		mail, err := replies.Email{}.Format(replies.Send{Event: e})
		if err != nil {
			t.Fatal(err)
		}
		push, err := replies.A2APushBody(e)
		if err != nil {
			t.Fatal(err)
		}
		for name, body := range map[string]string{"email": mail, "a2a push": push} {
			if strings.Contains(body, "internal") || strings.Contains(body, "Unaccepted") || !strings.Contains(body, "The result is not ready yet.") {
				t.Errorf("%s, %s: %s", name, reason, body)
			}
		}
	}
}

func TestBuildReplyKeepsLinesWithinTheMailLimit(t *testing.T) {
	raw, err := replies.BuildReply("a@x", "b@y", "s", "", nil, "<p>"+strings.Repeat("ответ ", 300)+"</p>")
	if err != nil {
		t.Fatal(err)
	}
	for i, line := range strings.Split(string(raw), "\r\n") {
		if len(line) > 998 {
			t.Errorf("line %d has %d bytes", i+1, len(line))
		}
	}
}
