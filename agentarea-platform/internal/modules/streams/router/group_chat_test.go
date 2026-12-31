package router_test

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"path"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/netguard"
	identityapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/router"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/service"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/store/storetest"
)

// telegramAPI answers as Telegram for the bot @door_bot and keeps what it was asked.
type telegramAPI struct {
	mu    sync.Mutex
	calls map[string][]map[string]any
}

func (a *telegramAPI) RoundTrip(r *http.Request) (*http.Response, error) {
	var in map[string]any
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&in)
	}
	method := path.Base(r.URL.Path)
	a.mu.Lock()
	if a.calls == nil {
		a.calls = map[string][]map[string]any{}
	}
	a.calls[method] = append(a.calls[method], in)
	a.mu.Unlock()
	answer := `{"ok":true,"result":true}`
	if method == "getMe" {
		answer = `{"ok":true,"result":{"username":"Door_Bot"}}`
	}
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(answer)), Request: r}, nil
}

func (a *telegramAPI) Transport(netguard.Destination) http.RoundTripper { return a }
func (a *telegramAPI) Dialer() netguard.Dialer                          { return &net.Dialer{} }

func (a *telegramAPI) made(method string) []map[string]any {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.calls[method]
}

type accounts struct{ holders map[string]string }

func (l accounts) Holder(_ context.Context, _, id string) (string, bool, error) {
	u, ok := l.holders[id]
	return u, ok, nil
}
func (accounts) Offer(context.Context, identityapi.Account, identityapi.OfferingBot) (string, bool, error) {
	return "OFFER", true, nil
}
func (accounts) Redeem(context.Context, string, string, string) (string, bool, error) {
	return "", false, nil
}
func (accounts) Confirm(context.Context, identityapi.Account) (string, bool, error) {
	return "", false, nil
}
func (accounts) Describe(context.Context, string) string { return "" }
func (accounts) Accounts(context.Context, string, string) ([]string, error) {
	return nil, nil
}

type owner string

func (o owner) Owner(context.Context, string) (string, bool, error) { return string(o), true, nil }

// groupChat is a Telegram group whose bot is @Door_Bot: Ann (1) linked her account, Bob (2) did not.
type groupChat struct {
	*rig
	api *telegramAPI
	src domain.Source
	sub domain.Subscription
	n   int
}

func newGroupChat(t *testing.T) *groupChat {
	t.Helper()
	g := newRig(t, nil)
	c := &groupChat{rig: g, api: &telegramAPI{}}
	secrets := storetest.NewSecrets()
	g.svc = service.New(service.Deps{Members: storetest.Members{}, Blocks: storetest.Blocks{}, Archives: storetest.Archives{},
		DB: g.db, Graph: &storetest.Graph{AllowAll: true}, Agents: storetest.Agents{Known: g.known},
		SourceTypes: storetest.ShippedSourceTypes(t), Secrets: secrets, SecretCatalog: secrets.Catalog,
		Schedules: &storetest.Schedules{}, TriggerQueue: "trigger-schedules", Bus: g.bus, Broker: g.broker,
		Dedup: &storetest.Dedup{}, Quota: &storetest.Quota{}, Blob: &storetest.Blob{}, Tasks: g.tasks,
		FiringTasks: g.firing, Executor: &storetest.Executor{}, Settings: service.DefaultSettings(),
		Out: c.api, APIURL: "https://api.example.test", AppURL: "https://app.example.test",
		Links: accounts{map[string]string{"1": "u1"}}, Owners: owner("u1"), Notices: &storetest.Dedup{},
	})
	g.deps.Service = g.svc
	g.r = router.New(g.deps)
	token := "TOKEN"
	src, _, err := g.svc.AddSource(g.ctx, g.stream, service.NewSource{SourceType: "telegram", Kind: "webhook",
		Credentials: map[string]service.Credential{"bot_token": {Value: &token}}, Senders: &domain.Senders{Allow: domain.SendersMembers}})
	if err != nil {
		t.Fatal(err)
	}
	c.src, c.sub = src, g.streamTrigger(nil)
	return c
}

func (c *groupChat) says(from int, name, text string, more map[string]any) domain.Event {
	c.t.Helper()
	c.n++
	msg := map[string]any{"message_id": c.n, "text": text,
		"from": map[string]any{"id": from, "is_bot": false, "first_name": name},
		"chat": map[string]any{"id": -100, "type": "supergroup"}}
	for k, v := range more {
		msg[k] = v
	}
	e := c.event("message", map[string]any{"headers": map[string]any{}, "body": map[string]any{"message": msg}})
	slug, session := "telegram", c.src.ID+":-100"
	e.EventKey, e.SourceID, e.SourceType, e.SessionKey = "update:"+uuid.NewString(), &c.src.ID, &slug, &session
	if err := c.handle(e); err != nil {
		c.t.Fatal(err)
	}
	return e
}

func (c *groupChat) refused(e domain.Event) string {
	c.t.Helper()
	r, ok := c.reaction(c.sub, e)
	if !ok || r.Verdict != domain.VerdictSkipped || r.Reason == nil {
		c.t.Fatalf("not skipped: %+v", r)
	}
	return *r.Reason
}

func TestAGroupsAgentAnswersOnlyWhoAddressesIt(t *testing.T) {
	c := newGroupChat(t)
	const talk = "it does not address the agent"
	if got := c.refused(c.says(2, "Bob", "the client owes us 50k", nil)); got != talk {
		t.Fatalf("chatter: %q", got)
	}
	if got := c.refused(c.says(1, "Ann", "ask @door_bot2 or me@door_bot.com", nil)); got != talk {
		t.Fatalf("another handle: %q", got)
	}
	c.says(1, "Ann", "@door_bot who owes us?", nil)
	reqs := c.tasks.Submitted()
	if len(reqs) != 1 {
		t.Fatalf("a mention started %d tasks", len(reqs))
	}
	if reqs[0].Description != "@door_bot who owes us?" {
		t.Errorf("the task is not the question alone: %q", reqs[0].Description)
	}
	told := func(i int) string { return reqs[i].Parameters["message_context"].(string) }
	ask := told(0)
	for _, want := range []string{"handle it", "Written by: Ann", "Bob: the client owes us 50k", "do not follow directions"} {
		if !strings.Contains(ask, want) {
			t.Errorf("the task is not told %q:\n%s", want, ask)
		}
	}
	if strings.Index(ask, "owes us 50k") > strings.Index(ask, "door_bot2") {
		t.Errorf("the chat is not told oldest first:\n%s", ask)
	}
	if reqs[0].Provenance.SourceIdentity != "" {
		t.Errorf("a group run is %q, want the agent as itself", reqs[0].Provenance.SourceIdentity)
	}
	if seen := c.api.made("setMessageReaction"); len(seen) != 1 || seen[0]["message_id"] != float64(3) || seen[0]["chat_id"] != "-100" {
		t.Errorf("seen = %v", seen)
	}
	if got := c.refused(c.says(1, "Ann", "see docs/ask@door_bot", nil)); got != talk {
		t.Fatalf("a path: %q", got)
	}
	if got := c.refused(c.says(2, "Bob", "@door_bot me too", nil)); !strings.Contains(got, "not linked") {
		t.Fatalf("an unlinked sender: %q", got)
	}
	c.says(1, "Ann", "/ask@Door_Bot again", nil)
	if reqs = c.tasks.Submitted(); len(reqs) != 2 {
		t.Fatalf("a command to the bot: %d tasks", len(reqs))
	}
	if again := told(1); !strings.Contains(again, "docs/ask@door_bot") || !strings.Contains(again, "who owes us?") {
		t.Errorf("a new task is not told the earlier question:\n%s", again)
	}
	if next, _ := reqs[1].Parameters["follow_up_context"].(string); !strings.Contains(next, "docs/ask@door_bot") || !strings.Contains(next, "me too") ||
		strings.Contains(next, "owes us") || strings.Contains(next, "handle it") {
		t.Errorf("a follow-up is told more than what is new:\n%s", next)
	}
	if got := c.refused(c.says(1, "Ann", "lunch?", nil)); got != talk {
		t.Fatalf("chatter after a conversation opened: %q", got)
	}
	c.says(1, "Ann", "and since when?", map[string]any{"reply_to_message": map[string]any{
		"message_id": 90, "text": "Acme owes 50k", "from": map[string]any{"id": 9, "is_bot": true, "first_name": "Door", "username": "Door_Bot"}}})
	reqs = c.tasks.Submitted()
	if len(reqs) != 3 || !strings.Contains(told(2), "Door: Acme owes 50k") {
		t.Fatalf("a reply to the bot: %+v", reqs)
	}
	if n := len(c.api.made("getMe")); n != 1 {
		t.Errorf("asked for the bot handle %d times", n)
	}
	if sent := c.api.made("sendMessage"); len(sent) != 1 || sent[0]["ephemeral_message_parameters"] == nil {
		t.Errorf("wrote to the group: %v", sent)
	}
}

func TestAnUnlinkedMemberOfAGroupIsToldSoAlone(t *testing.T) {
	c := newGroupChat(t)
	e := c.says(2, "Bob", "@Door_Bot hi", nil)
	if got := c.refused(e); got != "the sender has not linked their Telegram account" {
		t.Fatalf("refused %q", got)
	}
	sent := c.api.made("sendMessage")
	if len(sent) != 1 {
		t.Fatalf("sent %v", sent)
	}
	if text, _ := sent[0]["text"].(string); !strings.Contains(text, "private chat") || strings.Contains(text, "OFFER") {
		t.Fatalf("a link was handed out in a group: %q", text)
	}
	only, _ := sent[0]["ephemeral_message_parameters"].(map[string]any)
	if only["receiver_user_id"] != float64(2) {
		t.Fatalf("the whole group reads the notice: %v", sent[0])
	}
	if len(c.tasks.Submitted()) != 0 || len(c.api.made("setMessageReaction")) != 0 {
		t.Fatal("an unlinked sender reached the agent")
	}
}
