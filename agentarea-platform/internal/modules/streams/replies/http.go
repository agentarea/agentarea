package replies

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/domain"
)

// Send is one (event, target) a sender formats and sends.
type Send struct {
	Event     Event
	Target    Target
	Workspace scope.Workspace
	Owner     string
	// Reply is the catalog entry's reply block; set for the delivery address only.
	Reply *domain.Reply
}

// Sender formats an event for its channel and sends it. A *Fatal error is final; any other is retried.
type Sender interface {
	Format(s Send) (string, error)
	Send(ctx context.Context, s Send, message string) error
}

// Credentials reads the credentials of the source an address sends with, in the task's
// workspace; a *Fatal when there are none or they cannot be used.
type Credentials func(ctx context.Context, ws scope.Workspace, owner, credentialType, credentialKey string) (map[string]string, error)

const maxAnswer = 64 * 1024

func replyOf(s Send) (*domain.Reply, error) {
	if s.Reply == nil {
		return nil, fatalf("no reply block for %v", s.Target.Config["type"])
	}
	return s.Reply, nil
}

func credentialsOf(config map[string]any) (string, string, error) {
	kind, _ := config["credential_type"].(string)
	key, _ := config["credential_key"].(string)
	if kind == "" || key == "" {
		return "", "", fatalf("the delivery address names no source credentials")
	}
	return kind, key, nil
}

func (s Send) credentials(ctx context.Context, read Credentials) (map[string]string, error) {
	kind, key, err := credentialsOf(s.Target.Config)
	if err != nil {
		return nil, err
	}
	return read(ctx, s.Workspace, s.Owner, kind, key)
}

func formatInMarkup(s Send) (string, error) {
	reply, err := replyOf(s)
	if err != nil {
		return "", err
	}
	m, err := MarkupNamed(reply.Markup)
	if err != nil {
		return "", err
	}
	return FormatEvent(m, s.Event, s.Target.Presentation), nil
}

// HTTPReply is the one generic reply sender: the catalog entry's reply request, one HTTP call.
// An entry with a live block keeps one message per turn instead (LiveMessage under live:<task>):
// the first event posts it with the request, every later one edits it.
type HTTPReply struct {
	Credentials Credentials
	// Client calls the provider (netguard.Vendor).
	Client *http.Client
	// Redis holds the live messages; nil refuses an entry with a live block.
	Redis *redis.Client
}

const liveHTTPPrefix = "live:"

func (h HTTPReply) Format(s Send) (string, error) { return formatInMarkup(s) }

func (h HTTPReply) Send(ctx context.Context, s Send, message string) error {
	reply, err := replyOf(s)
	if err != nil {
		return err
	}
	chat, err := h.chat(ctx, s, reply)
	if err != nil {
		return err
	}
	if reply.Live != nil {
		return LiveMessage{Redis: h.Redis, Prefix: liveHTTPPrefix}.show(ctx, s, message, chat)
	}
	if message == "" {
		return nil
	}
	_, err = chat.call(ctx, reply.Request, chat.fit(message), nil, nil)
	return err
}

func (h HTTPReply) chat(ctx context.Context, s Send, reply *domain.Reply) (*httpChat, error) {
	kind := s.Target.Config["type"]
	if reply.Request == nil {
		return nil, fatalf("the %q reply block has no request", kind)
	}
	creds, err := s.credentials(ctx, h.Credentials)
	if err != nil {
		return nil, err
	}
	m, err := MarkupNamed(reply.Markup)
	if err != nil {
		return nil, err
	}
	target, _ := s.Target.Config["target"].(map[string]any)
	if target == nil {
		target = map[string]any{}
	}
	return &httpChat{h: h, reply: reply, kind: kind, markup: m, creds: creds, target: target}, nil
}

// httpChat is a chat the catalog's requests reach: the reply request posts, the live block's
// edit request edits.
type httpChat struct {
	h      HTTPReply
	reply  *domain.Reply
	kind   any
	markup Markup
	creds  map[string]string
	target map[string]any
}

func (c *httpChat) fit(text string) string { return Limited(c.markup, text, c.reply.Limit) }

func (c *httpChat) footer(context.Context) (string, error) { return "", nil }

func (c *httpChat) finished(context.Context) error { return nil }

func (c *httpChat) post(ctx context.Context, text string) (string, error) {
	answer, err := c.call(ctx, c.reply.Request, text, nil, nil)
	if err != nil {
		return "", err
	}
	id, ok := domain.Render(c.reply.Live.ID, domain.TemplateContext{Values: map[string]any{"answer": answer}})
	if !ok {
		return "", fatalf("the %q reply answer names no message id", c.kind)
	}
	return id, nil
}

func (c *httpChat) edit(ctx context.Context, id, text string) error {
	_, err := c.call(ctx, c.reply.Live.Edit, text, map[string]any{"id": id}, c.reply.Live.Gone)
	return err
}

// call renders one of the catalog's requests for this message and sends it; the answer is its
// JSON body, nil when it has none. A refusal naming one of gone is errLiveGone.
func (c *httpChat) call(ctx context.Context, req *domain.Request, message string, live map[string]any, gone []string) (map[string]any, error) {
	tc := domain.TemplateContext{Values: map[string]any{
		"credentials": c.creds, "target": c.target, "message": message, "live": live,
	}}
	return Call(ctx, c.h.Client, req, tc, fmt.Sprintf("%q reply", c.kind), c.reply.PermanentErrors, gone)
}

// Call renders one of the catalog's requests with tc and sends it through client; the answer is
// its JSON body, nil when it has none. what names the request in errors. An answer naming one
// of permanent is final, one naming one of gone is errLiveGone; see RaiseForReply for the rest.
func Call(ctx context.Context, client *http.Client, req *domain.Request, tc domain.TemplateContext, what string, permanent, gone []string) (map[string]any, error) {
	endpoint, ok := domain.Render(req.URL, tc)
	if !ok {
		return nil, fatalf("the %s URL cannot be filled for this task", what)
	}
	headers, _ := domain.RenderValue(req.Headers, tc).(map[string]any)
	var missing []string
	for k := range req.Headers {
		if _, ok := headers[k]; !ok {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		slices.Sort(missing)
		return nil, fatalf("the %s headers %s cannot be filled", what, strings.Join(missing, ", "))
	}
	var body io.Reader
	if rendered := domain.RenderValue(req.JSON, tc); req.JSON != nil && rendered != nil {
		raw, err := json.Marshal(rendered)
		if err != nil {
			return nil, fatalf("the %s body is malformed: %v", what, err)
		}
		body = bytes.NewReader(raw)
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, req.Method, endpoint, body)
	if err != nil {
		return nil, fatalf("the %s request is malformed: %v", what, err)
	}
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		text, _ := domain.Scalar(v)
		r.Header.Set(k, text)
	}
	resp, err := client.Do(r)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, fmt.Errorf("network: %w", err)
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	_ = resp.Body.Close()
	resp.Body = io.NopCloser(bytes.NewReader(raw))
	if refused(resp, raw) {
		for _, marker := range gone {
			if strings.Contains(string(raw), marker) {
				return nil, errLiveGone
			}
		}
	}
	if err := RaiseForReply(resp, permanent); err != nil {
		return nil, err
	}
	var answer map[string]any
	_ = json.Unmarshal(raw, &answer)
	return answer, nil
}

// RaiseForReply is raise_for_reply: nil for a delivered reply. An answer naming one of the
// entry's permanent errors is final; past that 429 and 5xx are retried, any other 4xx is final,
// and a 2xx refusal ({"ok": false}) is retried until the attempts run out.
func RaiseForReply(resp *http.Response, permanent []string) error {
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	_ = resp.Body.Close()
	if !refused(resp, raw) {
		return nil
	}
	status := resp.StatusCode
	text := []rune(string(raw))
	if len(text) > 300 {
		text = text[:300]
	}
	answer := string(text)
	for _, marker := range permanent {
		if strings.Contains(answer, marker) {
			return fatalf("refused %d: %s", status, answer)
		}
	}
	switch {
	case status == http.StatusTooManyRequests:
		return fmt.Errorf("rate limited: %s", answer)
	case status >= 500 || success(status):
		return fmt.Errorf("refused %d: %s", status, answer)
	}
	return fatalf("refused %d: %s", status, answer)
}

func success(status int) bool { return status >= 200 && status < 300 }

func refused(resp *http.Response, raw []byte) bool {
	if !success(resp.StatusCode) {
		return true
	}
	if !strings.Contains(resp.Header.Get("Content-Type"), "json") {
		return false
	}
	var answer map[string]any
	if json.Unmarshal(raw, &answer) != nil {
		return false
	}
	ok, has := answer["ok"]
	return has && ok == false
}
