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
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	identityapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/api"
	sandboxapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
)

// TelegramAPI is where the Telegram Bot API answers.
const TelegramAPI = "https://api.telegram.org"

// NoLinkPreview is the link_preview_options every bot message carries: a message may link the task's
// page, and Telegram would render a preview card of the webapp under it.
func NoLinkPreview() map[string]any { return map[string]any{"is_disabled": true} }

const (
	telegramLimit      = 4096
	telegramLivePrefix = "tg:live:"
	telegramLockPrefix = telegramLivePrefix + "lock:"
)

// TelegramLive streams a task's progress into one live Telegram message (LiveMessage under
// tg:live:<task>); the end of a turn sends the files it published. A failure
// and a question that waits for a person link the task's page.
type TelegramLive struct {
	Credentials Credentials
	Redis       *redis.Client
	// Client calls the Bot API (netguard.Vendor); API is its base, TelegramAPI when empty.
	Client *http.Client
	API    string
	// Files reads the files a task published; at the end of a turn the chat gets each new one.
	// Nil sends text only.
	Files sandboxapi.TaskFiles
	// AppURL is the webapp (AGENTAREA_APP_URL) and Slugs the workspaces' URL slugs, for the
	// link to the task's page. Either empty leaves the link out.
	AppURL string
	Slugs  identityapi.WorkspaceSlugs
	// LockTTL is how long the per-task lock lives between renewals; zero is 30s.
	LockTTL time.Duration
	// renewals, when set, drives the lock's renewals instead of a ticker; renewed hears each one done.
	renewals <-chan time.Time
	renewed  chan<- struct{}
}

func (t TelegramLive) Format(s Send) (string, error) { return formatInMarkup(s) }

func (t TelegramLive) live() LiveMessage {
	return LiveMessage{Redis: t.Redis, Prefix: telegramLivePrefix, LockTTL: t.LockTTL, renewals: t.renewals, renewed: t.renewed}
}

func (t TelegramLive) lock(ctx context.Context, taskID string) (func(), error) {
	return t.live().lock(ctx, taskID)
}

func (t TelegramLive) Send(ctx context.Context, s Send, message string) error {
	creds, err := s.credentials(ctx, t.Credentials)
	if err != nil {
		return err
	}
	token := creds["bot_token"]
	if token == "" {
		return fatalf("the source's credentials have no bot_token")
	}
	target, _ := s.Target.Config["target"].(map[string]any)
	chatID, ok := target["chat_id"]
	if !ok || chatID == nil {
		return fatalf("the delivery address has no chat_id")
	}
	reply, err := replyOf(s)
	if err != nil {
		return err
	}
	return t.live().show(ctx, s, message, &telegramChat{t: t, s: s, token: token, chatID: chatID,
		replyTo: target["message_id"], permanent: reply.PermanentErrors})
}

// telegramChat is one chat of a Telegram bot: MarkdownV2 text, sent again as plain text when
// Telegram cannot parse it.
type telegramChat struct {
	t               TelegramLive
	s               Send
	token           string
	chatID, replyTo any
	permanent       []string
	link, plainLink string
}

func (c *telegramChat) plain(text string) string {
	if c.link == "" {
		return StripMarkup(text)
	}
	return strings.Replace(StripMarkup(text), StripMarkup(c.link), c.plainLink, 1)
}

func (c *telegramChat) fit(text string) string {
	if r := []rune(text); len(r) > telegramLimit {
		return "…\n" + string(r[len(r)-(telegramLimit-3):])
	}
	return text
}

func (c *telegramChat) footer(ctx context.Context) (string, error) {
	var err error
	c.link, c.plainLink, err = c.t.taskLink(ctx, c.s)
	return c.link, err
}

func (c *telegramChat) finished(ctx context.Context) error {
	return c.t.sendOutputs(ctx, c.s, c.token, c.chatID)
}

func (c *telegramChat) post(ctx context.Context, text string) (string, error) {
	payload := map[string]any{"chat_id": c.chatID, "text": text, "parse_mode": "MarkdownV2", "link_preview_options": NoLinkPreview()}
	if truthy(c.replyTo) {
		payload["reply_to_message_id"] = c.replyTo
		payload["allow_sending_without_reply"] = true
	}
	status, body, err := c.t.call(ctx, c.token, "sendMessage", payload)
	if err == nil && status == http.StatusBadRequest && strings.Contains(strings.ToLower(string(body)), "parse") {
		payload["text"] = c.plain(text)
		delete(payload, "parse_mode")
		status, body, err = c.t.call(ctx, c.token, "sendMessage", payload)
	}
	if err != nil {
		return "", err
	}
	if err := raiseFor(status, body, c.permanent); err != nil {
		return "", err
	}
	var sent struct {
		Result struct {
			MessageID json.Number `json:"message_id"`
		} `json:"result"`
	}
	if json.Unmarshal(body, &sent) != nil {
		return "", nil
	}
	return sent.Result.MessageID.String(), nil
}

func (c *telegramChat) edit(ctx context.Context, msgID, text string) error {
	id, err := strconv.ParseInt(msgID, 10, 64)
	if err != nil {
		return fatalf("the live message id %q is not a number", msgID)
	}
	payload := map[string]any{"chat_id": c.chatID, "message_id": id, "text": text, "parse_mode": "MarkdownV2", "link_preview_options": NoLinkPreview()}
	status, body, err := c.t.call(ctx, c.token, "editMessageText", payload)
	if err != nil {
		return err
	}
	lower := strings.ToLower(string(body))
	if status == http.StatusBadRequest && strings.Contains(lower, "not modified") {
		return nil
	}
	if status == http.StatusBadRequest && (strings.Contains(lower, "message to edit not found") || strings.Contains(lower, "message can't be edited")) {
		return errLiveGone
	}
	if status == http.StatusBadRequest && strings.Contains(lower, "parse") {
		payload["text"] = c.plain(text)
		delete(payload, "parse_mode")
		if status, body, err = c.t.call(ctx, c.token, "editMessageText", payload); err != nil {
			return err
		}
	}
	return raiseFor(status, body, c.permanent)
}

// taskLink is the line that links the task's page in the webapp, as MarkdownV2 and as plain
// text; empty when the webapp or the workspace's slug is unknown.
func (t TelegramLive) taskLink(ctx context.Context, s Send) (string, string, error) {
	page, err := t.taskPage(ctx, s)
	if err != nil || page == "" {
		return "", "", err
	}
	return "[Open in AgentArea](" + strings.NewReplacer(`\`, `\\`, `)`, `\)`).Replace(page) + ")", "Open in AgentArea: " + page, nil
}

// taskPage is the task's page in the webapp; empty when the webapp or the workspace's slug is unknown.
func (t TelegramLive) taskPage(ctx context.Context, s Send) (string, error) {
	if t.AppURL == "" || t.Slugs == nil || s.Workspace.ID() == "" || s.Event.TaskID == "" {
		return "", nil
	}
	slug, err := t.Slugs.Slug(ctx, s.Workspace.ID())
	if errors.Is(err, identityapi.ErrWorkspaceNotFound) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("slug of workspace %s: %w", s.Workspace.ID(), err)
	}
	return TaskPageURL(t.AppURL, slug, s.Event.TaskID), nil
}

// TaskPageURL is a task's page in the webapp; behind sign-in, so a forwarded link opens nothing.
func TaskPageURL(appURL, slug, taskID string) string {
	return strings.TrimRight(appURL, "/") + "/w/" + url.PathEscape(slug) + "/tasks/" + url.PathEscape(taskID)
}

// TaskFileURL is one file of a task in the webapp's files view.
func TaskFileURL(taskPage, filePath string) string {
	return taskPage + "/files?file=" + url.QueryEscape(filePath)
}

// LinkedFile is the line a chat gets instead of a file too large to send: its name, size and link.
func LinkedFile(name string, size int64, link string) string {
	if size < 0 {
		return fmt.Sprintf("%s (over 50 MB): %s", name, link)
	}
	return fmt.Sprintf("%s (%.1f MB): %s", name, float64(size)/(1<<20), link)
}

// TelegramRefused is the Bot API refusing a message: its HTTP status and description.
type TelegramRefused struct {
	Status      int
	Description string
}

func (e *TelegramRefused) Error() string {
	return fmt.Sprintf("telegram refused the message (%d): %s", e.Status, e.Description)
}

// Message sends text to chatID as a new message of its own, plain text cut at Telegram's limit
// as a reply's text is. It answers the message's id and whether the text was cut; a refusal is
// a *TelegramRefused.
func (t TelegramLive) Message(ctx context.Context, token string, chatID any, text string) (int64, bool, error) {
	plain, err := MarkupNamed("plain")
	if err != nil {
		return 0, false, err
	}
	limit := telegramLimit
	cut := Limited(plain, text, &limit)
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	status, body, err := t.call(ctx, token, "sendMessage", map[string]any{"chat_id": chatID, "text": cut, "link_preview_options": NoLinkPreview()})
	if err != nil {
		return 0, false, err
	}
	var answer struct {
		Description string `json:"description"`
		Result      struct {
			MessageID int64 `json:"message_id"`
		} `json:"result"`
	}
	_ = json.Unmarshal(body, &answer)
	if err := raiseFor(status, body, nil); err != nil {
		if answer.Description == "" {
			answer.Description = err.Error()
		}
		return 0, false, &TelegramRefused{Status: status, Description: answer.Description}
	}
	return answer.Result.MessageID, cut != text, nil
}

func (t TelegramLive) call(ctx context.Context, token, method string, payload map[string]any) (int, []byte, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return 0, nil, fatalf("telegram %s payload: %v", method, err)
	}
	base := t.API
	if base == "" {
		base = TelegramAPI
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/bot"+token+"/"+method, bytes.NewReader(raw))
	if err != nil {
		return 0, nil, fatalf("telegram %s request: %v", method, err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := t.Client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return 0, nil, fmt.Errorf("network: telegram %s: %w", method, err)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	_ = resp.Body.Close()
	if err != nil {
		return 0, nil, fmt.Errorf("network: telegram %s answer: %w", method, err)
	}
	return resp.StatusCode, body, nil
}

func raiseFor(status int, body []byte, permanent []string) error {
	resp := &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(bytes.NewReader(body))}
	return RaiseForReply(resp, permanent)
}

var _ Sender = TelegramLive{}
var _ Sender = HTTPReply{}
