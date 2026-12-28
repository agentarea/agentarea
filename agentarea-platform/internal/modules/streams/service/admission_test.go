package service_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/netguard"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	identityapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/service"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/store/storetest"
)

type botAPI struct {
	mu   sync.Mutex
	sent []string
	// written are the Slack messages people really wrote, by channel and ts.
	written map[string]map[string]any
}

// wrote records that user really wrote text in channel at ts, as Slack would answer for it.
func (b *botAPI) wrote(channel, ts, user, text string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.written == nil {
		b.written = map[string]map[string]any{}
	}
	b.written[channel+"/"+ts] = map[string]any{"ts": ts, "user": user, "text": text}
}

func (b *botAPI) RoundTrip(r *http.Request) (*http.Response, error) {
	answer := `{"ok":true,"result":true}`
	switch {
	case strings.HasSuffix(r.URL.Path, "/getMe"):
		answer = `{"ok":true,"result":{"username":"door_bot"}}`
	case r.URL.Path == "/api/conversations.replies":
		q := r.URL.Query()
		b.mu.Lock()
		m, ok := b.written[q.Get("channel")+"/"+q.Get("ts")]
		b.mu.Unlock()
		messages := []any{}
		if ok && r.Header.Get("Authorization") == "Bearer xoxb-TOKEN" {
			messages = append(messages, m)
		}
		raw, _ := json.Marshal(map[string]any{"ok": true, "messages": messages})
		answer = string(raw)
	case r.URL.Path == "/api/auth.test":
		answer = `{"ok":true,"user":"agentarea"}`
	case r.URL.Path == "/api/chat.postEphemeral":
		var m struct {
			Channel string `json:"channel"`
			User    string `json:"user"`
			Text    string `json:"text"`
		}
		if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
			return nil, err
		}
		if r.Header.Get("Authorization") != "Bearer xoxb-TOKEN" {
			m.Text = "wrong bot: " + r.Header.Get("Authorization")
		}
		b.mu.Lock()
		b.sent = append(b.sent, m.Channel+"/"+m.User+": "+m.Text)
		b.mu.Unlock()
	case strings.HasSuffix(r.URL.Path, "/sendMessage"):
		var m struct {
			ChatID any    `json:"chat_id"`
			Text   string `json:"text"`
		}
		if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
			return nil, err
		}
		if !strings.HasPrefix(r.URL.Path, "/botTOKEN/") {
			m.Text = "wrong bot: " + r.URL.Path
		}
		b.mu.Lock()
		b.sent = append(b.sent, m.Text)
		b.mu.Unlock()
	}
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(answer)), Request: r}, nil
}

func (b *botAPI) Transport(netguard.Destination) http.RoundTripper { return b }
func (b *botAPI) Dialer() netguard.Dialer                          { return &net.Dialer{} }

func (b *botAPI) take() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := b.sent
	b.sent = nil
	return out
}

type links struct {
	holders map[string]string
	codes   map[string]string
	pending map[string]string
	offers  []identityapi.OfferingBot
	live    map[string]bool
	linked  identityapi.Account
	// accounts are each user's linked Telegram ids.
	accounts map[string][]string
}

func (l *links) Offer(_ context.Context, a identityapi.Account, bot identityapi.OfferingBot) (string, bool, error) {
	if l.live[a.ExternalID] {
		return "", false, nil
	}
	l.live[a.ExternalID] = true
	l.offers = append(l.offers, bot)
	return fmt.Sprintf("OFFER%d", len(l.offers)), true, nil
}

func (l *links) Holder(_ context.Context, _, id string) (string, bool, error) {
	u, ok := l.holders[id]
	return u, ok, nil
}

func (l *links) Redeem(_ context.Context, code, _, id string) (string, bool, error) {
	u, ok := l.codes[code]
	delete(l.codes, code)
	if ok {
		l.pending[id] = u
	}
	return u, ok, nil
}

func (l *links) Confirm(_ context.Context, a identityapi.Account) (string, bool, error) {
	id := a.ExternalID
	u, ok := l.pending[id]
	delete(l.pending, id)
	if !ok {
		return "", false, nil
	}
	if h, held := l.holders[id]; held && h != u {
		return "", false, identityapi.ErrAccountTaken
	}
	l.holders[id] = u
	l.linked = a
	return u, true, nil
}

func (l *links) Describe(context.Context, string) string { return "o***@example.com" }

func (l *links) Accounts(_ context.Context, userID, provider string) ([]string, error) {
	if provider != "telegram" {
		return nil, nil
	}
	return l.accounts[userID], nil
}

type owners struct{ owner string }

func (o owners) Owner(context.Context, string) (string, bool, error) { return o.owner, true, nil }

type door struct {
	blocks  storetest.Blocks
	svc     *service.Service
	ws      scope.Workspace
	src     domain.Source
	bot     *botAPI
	links   *links
	graph   *storetest.Graph
	notices *storetest.Dedup
}

func newDoor(t *testing.T, allow string) door {
	t.Helper()
	return newDoorOf(t, "telegram", "TOKEN", allow)
}

func newDoorOf(t *testing.T, slug, token, allow string) door {
	t.Helper()
	pool := storetest.Pool(t)
	ws := storetest.Workspace(t, pool)
	ctx, _ := storetest.Caller(context.Background(), ws, "owner")
	secrets := storetest.NewSecrets()
	d := door{ws: ws, blocks: storetest.Blocks{}, bot: &botAPI{}, graph: &storetest.Graph{}, notices: &storetest.Dedup{},
		links: &links{holders: map[string]string{}, codes: map[string]string{"CODE": "owner"}, pending: map[string]string{}, live: map[string]bool{}}}
	d.graph.AllowAll = true
	d.svc = service.New(service.Deps{
		DB: storetest.DB{Pool: pool}, Graph: d.graph, SourceTypes: storetest.ShippedSourceTypes(t),
		Secrets: secrets, SecretCatalog: secrets.Catalog, Blob: &storetest.Blob{}, Bus: &storetest.Bus{},
		Dedup: &storetest.Dedup{}, Quota: &storetest.Quota{}, Out: d.bot, APIURL: "https://api.example.test",
		Links: d.links, Blocks: d.blocks, Archives: storetest.Archives{}, Owners: owners{owner: "owner"}, Notices: d.notices, AppURL: "https://app.example.test/",
	})
	st, err := d.svc.CreateStream(ctx, slug+"-"+uuid.NewString()[:8], "")
	if err != nil {
		t.Fatal(err)
	}
	creds := map[string]service.Credential{"bot_token": value(token)}
	if slug == "slack" {
		creds["signing_secret"] = value("SECRET")
	}
	d.src, _, err = d.svc.AddSource(ctx, st.ID, service.NewSource{SourceType: slug, Kind: "webhook",
		Credentials: creds, Senders: &domain.Senders{Allow: allow}})
	if err != nil {
		t.Fatal(err)
	}
	d.bot.take()
	return d
}

func (d door) admit(t *testing.T, from int, chat, text string) (service.Admitted, string) {
	t.Helper()
	body := map[string]any{"message": map[string]any{
		"from": map[string]any{"id": from, "is_bot": false, "username": "alice", "first_name": "Alice", "last_name": "Liddell"},
		"chat": map[string]any{"id": from, "type": chat},
		"text": text,
	}}
	return d.admitBody(t, "telegram", body)
}

func (d door) admitBody(t *testing.T, slug string, body map[string]any) (service.Admitted, string) {
	t.Helper()
	e := domain.Event{ID: uuid.NewString(), StreamID: d.src.StreamID, WorkspaceID: d.ws.ID(),
		SourceID: &d.src.ID, SourceType: &slug, Data: map[string]any{"body": body, "headers": map[string]any{}}}
	ctx := context.Background()
	dr, err := d.svc.EventAdmission(ctx, d.ws, e)
	if err != nil || dr == nil {
		t.Fatalf("door %+v %v", dr, err)
	}
	a, refused, err := d.svc.Admit(ctx, d.ws, domain.Trigger{ID: "trig", WorkspaceID: d.ws.ID(), AgentID: "agent"}, e, *dr)
	if err != nil {
		t.Fatal(err)
	}
	return a, refused
}

func TestATelegramSenderLinksFromInsideTheChatThenReachesTheAgent(t *testing.T) {
	d := newDoor(t, domain.SendersMembers)
	if _, refused := d.admit(t, 42, "private", "hello"); refused != "the sender has not linked their Telegram account" {
		t.Fatalf("refused %q", refused)
	}
	if sent := d.bot.take(); len(sent) != 1 || !strings.Contains(sent[0], "https://app.example.test/link/telegram?code=OFFER1") ||
		strings.Contains(sent[0], "bot=") {
		t.Fatalf("sent %q", sent)
	}
	bot := identityapi.OfferingBot{WorkspaceID: d.ws.ID(), SourceID: d.src.ID, Username: "door_bot"}
	if len(d.links.offers) != 1 || d.links.offers[0] != bot {
		t.Fatalf("offered %+v", d.links.offers)
	}
	d.admit(t, 42, "private", "again")
	if sent := d.bot.take(); len(sent) != 0 {
		t.Fatalf("told twice while the link lives: %q", sent)
	}
	delete(d.links.live, "42")
	d.admit(t, 42, "private", "after the link expired or was used")
	if sent := d.bot.take(); len(sent) != 1 || !strings.Contains(sent[0], "code=OFFER2") {
		t.Fatalf("no fresh link: %q", sent)
	}

	if _, refused := d.admit(t, 42, "private", "/start link_CODE"); refused != "account link requested" {
		t.Fatalf("refused %q", refused)
	}
	if sent := d.bot.take(); len(sent) != 1 || !strings.HasPrefix(sent[0], "Link this Telegram account to o***@example.com? Send /confirm") {
		t.Fatalf("sent %q", sent)
	}
	if _, refused := d.admit(t, 42, "private", "/confirm"); refused != "account link confirmation" {
		t.Fatalf("refused %q", refused)
	}
	if sent := d.bot.take(); len(sent) != 1 || sent[0] != "Done: this Telegram account is linked to o***@example.com." {
		t.Fatalf("sent %q", sent)
	}
	if want := (identityapi.Account{Provider: "telegram", ExternalID: "42"}); d.links.linked != want {
		t.Fatalf("linked %+v", d.links.linked)
	}

	a, refused := d.admit(t, 42, "private", "hello")
	if refused != "" || a.UserID != "owner" || a.Sender != "" || a.BatchKey() != "owner" {
		t.Fatalf("admitted %+v refused %q", a, refused)
	}
}

func TestATelegramDoorRefusesWhoItCannotAnswerFor(t *testing.T) {
	d := newDoor(t, domain.SendersOwner)
	d.links.holders["7"] = "stranger"
	d.links.holders["42"] = "owner"
	if a, refused := d.admit(t, 42, "group", "hi"); refused != "" || a.UserID != "" || a.Sender != "telegram:42" || a.BatchKey() != "telegram:42@42" {
		t.Fatalf("a group run is the agent's: %+v %q", a, refused)
	}
	if _, refused := d.admit(t, 7, "private", "hi"); !strings.HasPrefix(refused, "only the source's owner may write") {
		t.Fatalf("stranger: %q", refused)
	}
	if sent := d.bot.take(); len(sent) != 0 {
		t.Fatalf("a private bot answered a linked stranger: %q", sent)
	}
	if _, refused := d.admit(t, 42, "private", "/start link_USED"); refused != "account link requested" {
		t.Fatalf("used code: %q", refused)
	}
	if sent := d.bot.take(); len(sent) != 1 || !strings.HasPrefix(sent[0], "This link has expired") {
		t.Fatalf("sent %q", sent)
	}
	d.graph.AllowAll = false
	if _, refused := d.admit(t, 42, "private", "hi"); refused != "user owner may not run agent agent" {
		t.Fatalf("no execute: %q", refused)
	}
	if sent := d.bot.take(); len(sent) != 1 || !strings.Contains(sent[0], "doesn't have access") {
		t.Fatalf("sent %q", sent)
	}
}

func TestAPrivateTelegramBotSaysNothingToStrangers(t *testing.T) {
	d := newDoor(t, domain.SendersOwner)
	if _, refused := d.admit(t, 99, "private", "hello"); refused != "the sender has not linked their Telegram account" {
		t.Fatalf("refused %q", refused)
	}
	if sent := d.bot.take(); len(sent) != 0 || len(d.links.offers) != 0 {
		t.Fatalf("a private bot offered a link to a stranger: sent %q offered %+v", sent, d.links.offers)
	}
	if _, refused := d.admit(t, 99, "private", "/start link_CODE"); refused != "account link requested" {
		t.Fatalf("the owner's own link from the app must still work: %q", refused)
	}
}

// slackSays is a Slack event from user (a bot when bot is set) in channel, a DM when im, that
// user really wrote.
func (d door) slackSays(t *testing.T, user, channel string, im, bot bool) (service.Admitted, string) {
	t.Helper()
	if !bot {
		d.bot.wrote(channel, "1.1", user, "hi")
	}
	return d.slackForged(t, user, channel, im, bot)
}

// slackForged is a Slack event signed with the source's secret that nobody wrote in Slack.
func (d door) slackForged(t *testing.T, user, channel string, im, bot bool) (service.Admitted, string) {
	t.Helper()
	event := map[string]any{"type": "message", "user": user, "channel": channel, "text": "hi", "ts": "1.1"}
	if im {
		event["channel_type"] = "im"
	} else {
		event["channel_type"] = "channel"
	}
	if bot {
		event["bot_id"] = "B1"
	}
	return d.admitBody(t, "slack", map[string]any{"team_id": "T1", "event": event})
}

func TestInAChannelARunIsTheAgentsEvenForALinkedMember(t *testing.T) {
	d := newDoorOf(t, "slack", "xoxb-TOKEN", domain.SendersMembers)
	d.links.holders["T1:U1"] = "member"
	a, refused := d.slackSays(t, "U1", "C1", false, false)
	if refused != "" || a.UserID != "" || a.Sender != "slack:T1:U1" {
		t.Fatalf("channel: %+v %q", a, refused)
	}
	a, refused = d.slackSays(t, "U1", "D1", true, false)
	if refused != "" || a.UserID != "member" || a.Sender != "" {
		t.Fatalf("DM: %+v %q", a, refused)
	}
}

func TestAnUnlinkedSlackMemberIsToldPrivatelyHowToLink(t *testing.T) {
	d := newDoorOf(t, "slack", "xoxb-TOKEN", domain.SendersMembers)
	if _, refused := d.slackSays(t, "U2", "C1", false, false); refused != "the sender has not linked their Slack account" {
		t.Fatalf("refused %q", refused)
	}
	sent := d.bot.take()
	if len(sent) != 1 || !strings.HasPrefix(sent[0], "C1/U2: This bot answers only people who linked their Slack account") ||
		!strings.Contains(sent[0], "https://app.example.test/link/slack?code=OFFER1") {
		t.Fatalf("sent %q", sent)
	}
	bot := identityapi.OfferingBot{WorkspaceID: d.ws.ID(), SourceID: d.src.ID, Username: "agentarea"}
	if len(d.links.offers) != 1 || d.links.offers[0] != bot {
		t.Fatalf("offered %+v", d.links.offers)
	}
	if _, refused := d.slackSays(t, "B9", "C1", false, true); refused != "the sender is a bot" {
		t.Fatalf("bot: %q", refused)
	}
	d.graph.AllowAll = false
	d.links.holders["T1:U3"] = "member"
	if _, refused := d.slackSays(t, "U3", "C1", false, false); refused != "user member may not run agent agent" {
		t.Fatalf("no execute: %q", refused)
	}
	if sent := d.bot.take(); len(sent) != 1 || !strings.Contains(sent[0], "doesn't have access") {
		t.Fatalf("sent %q", sent)
	}
}

func TestWhenAnyoneMayWriteNobodyLinksAndOnlyALinkedMemberInPrivateRunsAsThemselves(t *testing.T) {
	d := newDoorOf(t, "slack", "xoxb-TOKEN", domain.SendersAnyone)
	for _, c := range []struct {
		name          string
		user, channel string
		im, bot       bool
	}{{"stranger in a channel", "U9", "C1", false, false}, {"stranger in a DM", "U9", "D9", true, false},
		{"another bot", "U8", "C1", false, true}} {
		a, refused := d.slackSays(t, c.user, c.channel, c.im, c.bot)
		if refused != "" || a.UserID != "" || a.Sender != "slack:T1:"+c.user {
			t.Fatalf("%s: %+v %q", c.name, a, refused)
		}
	}
	d.links.holders["T1:U1"] = "member"
	if a, _ := d.slackSays(t, "U1", "C1", false, false); a.UserID != "" {
		t.Fatalf("a linked member's channel run is theirs: %+v", a)
	}
	if a, _ := d.slackSays(t, "U1", "D1", true, false); a.UserID != "member" {
		t.Fatalf("a linked member's DM is the agent's: %+v", a)
	}
	d.graph.AllowAll = false
	if a, refused := d.slackSays(t, "U1", "D1", true, false); refused != "" || a.UserID != "" {
		t.Fatalf("a member without execute runs as themselves: %+v %q", a, refused)
	}
	if sent := d.bot.take(); len(sent) != 0 || len(d.links.offers) != 0 {
		t.Fatalf("anyone-may-write told someone something: %q %+v", sent, d.links.offers)
	}
}

func TestListedSlackAccountsRunAsTheOwnerOnlyWhileTheOwnerMayRunTheAgent(t *testing.T) {
	d := newDoorOf(t, "slack", "xoxb-TOKEN", domain.SendersIDs)
	ctx, _ := storetest.Caller(context.Background(), d.ws, "owner")
	if _, err := d.svc.SetSourceSenders(ctx, d.src.StreamID, d.src.ID, domain.Senders{Allow: domain.SendersIDs, IDs: []string{"T1:U1"}}); err != nil {
		t.Fatal(err)
	}
	if _, refused := d.slackSays(t, "U2", "D2", true, false); refused != "the sender is not on the source's list" {
		t.Fatalf("unlisted: %q", refused)
	}
	if a, refused := d.slackSays(t, "U1", "C1", false, false); refused != "" || a.UserID != "" || a.Sender != "slack:T1:U1" {
		t.Fatalf("channel: %+v %q", a, refused)
	}
	if a, refused := d.slackSays(t, "U1", "D1", true, false); refused != "" || a.UserID != "owner" {
		t.Fatalf("DM: %+v %q", a, refused)
	}
	d.graph.AllowAll = false
	if _, refused := d.slackSays(t, "U1", "D1", true, false); refused != "user owner may not run agent agent" {
		t.Fatalf("an owner without execute answers for a listed account: %q", refused)
	}
}

func TestASlackCommandAndAReactionNameTheirSender(t *testing.T) {
	d := newDoorOf(t, "slack", "xoxb-TOKEN", domain.SendersAnyone)
	command := map[string]any{"team_id": "T1", "user_id": "U1", "channel_id": "C1", "command": "/ask", "text": "hi"}
	if a, refused := d.admitBody(t, "slack", command); refused != "" || a.Sender != "slack:T1:U1" {
		t.Fatalf("command: %+v %q", a, refused)
	}
	reaction := map[string]any{"team_id": "T1", "event": map[string]any{"type": "reaction_added", "user": "U2",
		"reaction": "eyes", "item": map[string]any{"type": "message", "channel": "C1", "ts": "1.1"}}}
	if a, refused := d.admitBody(t, "slack", reaction); refused != "" || a.Sender != "slack:T1:U2" {
		t.Fatalf("reaction: %+v %q", a, refused)
	}
	edited := map[string]any{"team_id": "T1", "event": map[string]any{"type": "message", "subtype": "message_changed",
		"channel": "C1", "channel_type": "channel", "message": map[string]any{"bot_id": "B1", "text": "x"}}}
	d2 := newDoorOf(t, "slack", "xoxb-TOKEN", domain.SendersMembers)
	if _, refused := d2.admitBody(t, "slack", edited); refused != "the sender is a bot" {
		t.Fatalf("a bot's edit: %q", refused)
	}
}

func TestAForgedSlackDMRunsAsNobody(t *testing.T) {
	d := newDoorOf(t, "slack", "xoxb-TOKEN", domain.SendersMembers)
	d.links.holders["T1:U1"] = "member"
	if _, refused := d.slackForged(t, "U1", "D1", true, false); refused != "Slack does not confirm the sender wrote this in private" {
		t.Fatalf("a DM nobody wrote: %q", refused)
	}
	d.bot.wrote("C1", "1.1", "U1", "hi")
	if _, refused := d.slackForged(t, "U1", "C1", true, false); refused != "Slack does not confirm the sender wrote this in private" {
		t.Fatalf("a channel message passed off as a DM: %q", refused)
	}
	d.bot.wrote("D1", "1.1", "U1", "something else")
	if _, refused := d.slackForged(t, "U1", "D1", true, false); refused != "Slack does not confirm the sender wrote this in private" {
		t.Fatalf("a real DM's ts with other words: %q", refused)
	}
	if a, refused := d.slackSays(t, "U1", "D1", true, false); refused != "" || a.UserID != "member" {
		t.Fatalf("a real DM: %+v %q", a, refused)
	}
	if sent := d.bot.take(); len(sent) != 0 {
		t.Fatalf("answered a forged sender: %q", sent)
	}
}

// A chat message carries no credential the gate could refuse, and a source may admit its sender by
// the account's id alone.
func TestABlockedPersonRunsNothingThroughTheirLinkedAccount(t *testing.T) {
	for _, allow := range []string{domain.SendersMembers, domain.SendersOwner, domain.SendersAnyone} {
		d := newDoor(t, allow)
		d.links.holders["7"] = "owner"
		if a, refused := d.admit(t, 7, "private", "hi"); refused != "" || a.UserID != "owner" {
			t.Fatalf("%s before the block: %+v %q", allow, a, refused)
		}
		d.blocks["owner"] = true
		for _, chat := range []string{"private", "group"} {
			if a, refused := d.admit(t, 7, chat, "@bot hi"); refused == "" {
				t.Errorf("%s, %s: a blocked person was admitted: %+v", allow, chat, a)
			}
		}
	}
}

func TestABlockedPersonOnASourcesListIsNotAnsweredAndABlockedOwnerAnswersForNobody(t *testing.T) {
	d := newDoorOf(t, "slack", "xoxb-TOKEN", domain.SendersIDs)
	ctx, _ := storetest.Caller(context.Background(), d.ws, "owner")
	if _, err := d.svc.SetSourceSenders(ctx, d.src.StreamID, d.src.ID, domain.Senders{Allow: domain.SendersIDs, IDs: []string{"T1:U1"}}); err != nil {
		t.Fatal(err)
	}
	d.links.holders["T1:U1"] = "u1"
	d.blocks["u1"] = true
	for _, dm := range []bool{true, false} {
		if a, refused := d.slackSays(t, "U1", "D1", dm, false); refused == "" {
			t.Errorf("dm %t: a blocked person was admitted: %+v", dm, a)
		}
	}
	delete(d.blocks, "u1")
	d.blocks["owner"] = true
	if a, refused := d.slackSays(t, "U1", "D1", true, false); refused == "" {
		t.Errorf("a run started as a blocked owner: %+v", a)
	}
}
