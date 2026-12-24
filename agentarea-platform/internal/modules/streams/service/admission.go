package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/netguard"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	identityapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/replies"
)

// Telegram is the identity Telegram's bots link senders under.
const Telegram = "telegram"

// The link handshake an unlinked sender may run, and how often a refused sender hears why.
const (
	LinkCommand    = "/start link_"
	ConfirmCommand = "/confirm"
	NoticeInterval = 24 * time.Hour
	NoticePrefix   = "telegram-sender-notice"
)

// ErrAdmissionUnwired: the process has no sender admission, so nobody gets through.
var ErrAdmissionUnwired = errors.New("no sender admission is wired for this source")

// Door is event_admission's EventAdmission: the admission the event's source type asks for, the
// source whose bot answers, and the source's own choice of who gets through. Name is how the
// type is called ("Telegram", "Slack"). OwnerID is whoever made that choice, "" for a source that
// never chose.
type Door struct {
	Admission domain.Admission
	Source    domain.Source
	Slug      string
	Name      string
	Senders   domain.Senders
	OwnerID   string
}

// Admitted is who the run of an admitted event is for: UserID, or "" when the run is the agent's,
// as the trigger's owner set it up. Sender names the sender a run answers for when it is not
// their own. Chat is the chat many people read the event was written in, "" for a private one.
type Admitted struct {
	UserID string
	Sender string
	Chat   string
}

// BatchKey names the batch an admitted event joins: one per sender and shared chat, so a batch
// never carries what was said in one chat into the answer to another.
func (a Admitted) BatchKey() string {
	key := firstOf(a.Sender, a.UserID)
	if a.Chat != "" {
		key += "@" + a.Chat
	}
	return key
}

// sender is the one who wrote an event, as the type's admission reads it.
type sender struct {
	identity, externalID, chatID, text string
	username, name                     string
	private, isBot                     bool
}

func (t sender) account() identityapi.Account {
	return identityapi.Account{Provider: t.identity, ExternalID: t.externalID, Username: t.username, Name: t.name}
}

// key is how a sender a run answers for is named in batches.
func (t sender) key() string { return t.identity + ":" + t.externalID }

func templateContext(data map[string]any) domain.TemplateContext {
	headers := map[string]string{}
	if raw, ok := data["headers"].(map[string]any); ok {
		for k, v := range raw {
			if s, ok := v.(string); ok {
				headers[k] = s
			}
		}
	}
	return domain.TemplateContext{Body: data["body"], Headers: headers}
}

func senderOf(a domain.Admission, data map[string]any) (sender, bool) {
	c := templateContext(data)
	externalID, ok := domain.RenderFirst(a.ExternalID, c)
	if !ok {
		return sender{}, false
	}
	chatID, ok := domain.RenderFirst(a.Chat, c)
	if !ok {
		return sender{}, false
	}
	private, _ := domain.RenderFirst(a.Private, c)
	isBot, _ := domain.RenderFirst(a.IsBot, c)
	text, _ := domain.RenderFirst(a.Text, c)
	username, _ := domain.RenderFirst(a.Username, c)
	first, _ := domain.RenderFirst(a.FirstName, c)
	last, _ := domain.RenderFirst(a.LastName, c)
	return sender{
		identity: a.Identity, externalID: externalID, chatID: chatID, text: strings.TrimSpace(text),
		username: username, name: strings.TrimSpace(first + " " + last),
		private: private == a.PrivateValue, isBot: isBot != "" && isBot != "false",
	}, true
}

// Admit is the sender admission of every type that has one: whether the sender may reach the
// agent, and whose run it is.
//
// Who may write is the source's choice: anyone, listed accounts, linked members who may run the
// agent, or the source's owner alone. Whose run it is follows from where they wrote: in a private
// chat a linked sender who may run the agent runs it as themselves, and the source's owner answers
// for listed accounts; anywhere else the run is the agent's, so a chat many people read never
// shows what only its sender may see. A type whose admission keeps to private chats ignores the
// others. A bot answers "who is this?" and nothing more: an unlinked sender is told once a day how
// to link, a linked one without access that they have none, and other bots are ignored unless
// anyone may write. The link handshake runs first, the one thing an unlinked sender may do.
func (s *Service) Admit(ctx context.Context, ws scope.Workspace, t domain.Trigger, e domain.Event, door Door) (Admitted, string, error) {
	if s.d.Links == nil || s.d.Owners == nil || s.d.Notices == nil {
		return Admitted{}, "", ErrAdmissionUnwired
	}
	from, ok := senderOf(door.Admission, e.Data)
	if !ok {
		return Admitted{}, "the update names no sender", nil
	}
	a, refused, err := s.admit(ctx, ws, t, e, door, from)
	if err == nil && refused == "" && !from.private {
		a.Chat = from.chatID
	}
	return a, refused, err
}

func (s *Service) admit(ctx context.Context, ws scope.Workspace, t domain.Trigger, e domain.Event, door Door, from sender) (Admitted, string, error) {
	anyone := door.Senders.Allow == domain.SendersAnyone
	if from.isBot && !anyone {
		return Admitted{}, "the sender is a bot", nil
	}
	if !from.private && door.Admission.Chats != domain.ChatsAny {
		return Admitted{}, "only private chats reach the agent", nil
	}
	bot := botOf{s: s, ws: ws, door: door, body: e.Data}
	if from.private && door.Admission.Proof != nil {
		proven, err := bot.proves(ctx, *door.Admission.Proof)
		if err != nil {
			return Admitted{}, "", err
		}
		if !proven {
			return Admitted{}, fmt.Sprintf("%s does not confirm the sender wrote this in private", door.Name), nil
		}
	}
	if from.private {
		if code, ok := strings.CutPrefix(from.text, LinkCommand); ok {
			return Admitted{}, "account link requested", s.redeem(ctx, bot, from, strings.TrimSpace(code))
		}
		if from.text == ConfirmCommand {
			return Admitted{}, "account link confirmation", s.confirm(ctx, bot, from)
		}
	}
	holder, linked, err := s.d.Links.Holder(ctx, from.identity, from.externalID)
	if err != nil {
		return Admitted{}, "", err
	}
	if linked {
		blocked, err := s.d.Blocks.Blocked(ctx, holder)
		if err != nil {
			return Admitted{}, "", err
		}
		if blocked {
			return Admitted{}, fmt.Sprintf("user %s is blocked", holder), nil
		}
	}
	switch door.Senders.Allow {
	case domain.SendersAnyone:
		return s.ownRunOrAgents(ctx, t, from, holder)
	case domain.SendersIDs:
		if !contains(door.Senders.IDs, from.externalID) {
			return Admitted{}, "the sender is not on the source's list", nil
		}
		if !from.private {
			return Admitted{Sender: from.key()}, "", nil
		}
		if door.OwnerID == "" {
			return Admitted{}, "the source has no owner to answer for its senders", nil
		}
		return s.runAs(ctx, t, bot, from, door.OwnerID, Admitted{UserID: door.OwnerID, Sender: from.key()})
	}
	unlinked := fmt.Sprintf("the sender has not linked their %s account", door.Name)
	if !linked {
		if door.Senders.Allow == domain.SendersOwner {
			return Admitted{}, unlinked, nil
		}
		if !from.private && door.Admission.SharedNotice != nil {
			return Admitted{}, unlinked, s.notifyOnce(ctx, t, bot, from, "unlinked",
				fmt.Sprintf("I answer only people who linked their %s account to AgentArea. Write to me in a private chat and I will send you the link.", door.Name))
		}
		return Admitted{}, unlinked, s.offerLink(ctx, bot, from)
	}
	if door.Senders.Allow == domain.SendersOwner && holder != door.OwnerID {
		return Admitted{}, fmt.Sprintf("only the source's owner may write; %s is not", holder), nil
	}
	if !from.private {
		return s.runAs(ctx, t, bot, from, holder, Admitted{Sender: from.key()})
	}
	return s.runAs(ctx, t, bot, from, holder, Admitted{UserID: holder})
}

// runAs admits as admitted when userID, who answers for the sender, may run the agent; otherwise
// the sender is refused and told once that they have no access.
func (s *Service) runAs(ctx context.Context, t domain.Trigger, bot botOf, from sender, userID string, admitted Admitted) (Admitted, string, error) {
	may, err := s.mayRun(ctx, userID, t.WorkspaceID, t.AgentID)
	if err != nil {
		return Admitted{}, "", err
	}
	if !may {
		return Admitted{}, fmt.Sprintf("user %s may not run agent %s", userID, t.AgentID),
			s.notifyOnce(ctx, t, bot, from, "denied", "Your account doesn't have access to this agent. Ask its owner to grant it.")
	}
	return admitted, "", nil
}

// ownRunOrAgents is a sender anyone may be: their own run when they wrote in private, linked, and
// may run the agent; the agent's run otherwise. holder is empty for one who is not linked.
func (s *Service) ownRunOrAgents(ctx context.Context, t domain.Trigger, from sender, holder string) (Admitted, string, error) {
	agents := Admitted{Sender: from.key()}
	if !from.private || from.isBot || holder == "" {
		return agents, "", nil
	}
	may, err := s.mayRun(ctx, holder, t.WorkspaceID, t.AgentID)
	if err != nil || !may {
		return agents, "", err
	}
	return Admitted{UserID: holder}, "", nil
}

// mayRun is InvokerAuthority.may_run: the workspace's owner or a member, who holds execute on
// the agent and is not blocked.
func (s *Service) mayRun(ctx context.Context, userID, workspaceID, agentID string) (bool, error) {
	if blocked, err := s.d.Blocks.Blocked(ctx, userID); err != nil || blocked {
		return false, err
	}
	owner, ok, err := s.d.Owners.Owner(ctx, workspaceID)
	if err != nil {
		return false, err
	}
	if !ok || owner != userID {
		member, err := authz.IsWorkspaceMember(ctx, s.d.Graph, workspaceID, userID)
		if err != nil || !member {
			return false, err
		}
	}
	return s.perms.Check(ctx, authz.UserSubject(userID), "execute", "agent", agentID)
}

func (s *Service) redeem(ctx context.Context, bot botOf, from sender, code string) error {
	userID, ok, err := s.d.Links.Redeem(ctx, code, from.identity, from.externalID)
	if err != nil {
		return err
	}
	if !ok {
		bot.reply(ctx, from, "This link has expired or was already used. Open the link page again for a new one.")
		return nil
	}
	bot.reply(ctx, from, fmt.Sprintf("Link this %s account to %s? Send %s within 10 minutes. "+
		"If you did not ask for this, ignore this message.", bot.door.Name, s.d.Links.Describe(ctx, userID), ConfirmCommand))
	return nil
}

func (s *Service) confirm(ctx context.Context, bot botOf, from sender) error {
	userID, ok, err := s.d.Links.Confirm(ctx, from.account())
	if errors.Is(err, identityapi.ErrAccountTaken) {
		bot.reply(ctx, from, fmt.Sprintf("This %s account is already linked to another AgentArea account. Unlink it there first.", bot.door.Name))
		return nil
	}
	if err != nil {
		return err
	}
	if !ok {
		bot.reply(ctx, from, "There is nothing to confirm.")
		return nil
	}
	bot.reply(ctx, from, fmt.Sprintf("Done: this %s account is linked to %s.", bot.door.Name, s.d.Links.Describe(ctx, userID)))
	return nil
}

// offerLink answers an unlinked sender with a link that already names their account: opened by
// a signed-in member of the bot's workspace, it links the account after one confirmation. A
// sender hears it while no earlier link of this bot's is unspent: writing after the link expired
// or was used brings a fresh one.
func (s *Service) offerLink(ctx context.Context, bot botOf, from sender) error {
	code, issued, err := s.d.Links.Offer(ctx, from.account(), identityapi.OfferingBot{
		WorkspaceID: bot.ws.ID(), SourceID: bot.door.Source.ID, Username: bot.username(ctx)})
	if err != nil || !issued {
		return err
	}
	link := strings.TrimRight(s.d.AppURL, "/") + "/link/" + url.PathEscape(from.identity) + "?" + url.Values{"code": {code}}.Encode()
	bot.reply(ctx, from, fmt.Sprintf("This bot answers only people who linked their %s account to AgentArea "+
		"and were given access. Link this %s account here (the link works for %d minutes): %s",
		bot.door.Name, bot.door.Name, int(identityapi.OfferTTL/time.Minute), link))
	return nil
}

func (s *Service) notifyOnce(ctx context.Context, t domain.Trigger, bot botOf, from sender, kind, text string) error {
	if !from.private {
		kind += ":shared"
	}
	first, err := s.d.Notices.Claim(ctx, t.ID+":"+from.externalID+":"+kind, NoticeInterval)
	if err != nil {
		return err
	}
	if first {
		bot.reply(ctx, from, text)
	}
	return nil
}

// botOf is the bot that answers a sender: the one whose credentials the source stores, through
// the requests its type's admission names. A reply that cannot be sent is logged; the sender
// stays refused either way.
type botOf struct {
	s    *Service
	ws   scope.Workspace
	door Door
	body map[string]any
}

func (b botOf) credentials(ctx context.Context) map[string]string {
	key := ""
	if b.door.Source.CredentialKey != nil {
		key = *b.door.Source.CredentialKey
	}
	creds, err := b.s.SourceCredentials(ctx, b.ws, b.door.Source.CreatedBy, b.door.Slug, key)
	if err != nil {
		b.s.log.ErrorContext(ctx, "The source's credentials cannot be read", "source_id", b.door.Source.ID, "error", err.Error())
		return nil
	}
	return creds
}

func (b botOf) call(ctx context.Context, req *domain.Request, values map[string]any) (map[string]any, error) {
	if b.s.d.Out == nil {
		return nil, errors.New("outbound HTTP is not wired")
	}
	tc := templateContext(b.body)
	tc.Values = values
	client := &http.Client{Transport: b.s.d.Out.Transport(netguard.Vendor)}
	return replies.Call(ctx, client, req, tc, fmt.Sprintf("%q admission", b.door.Slug), nil, nil)
}

// proves asks the messenger whether the event happened as it says: every condition of the proof
// holds against the event and the messenger's answer.
func (b botOf) proves(ctx context.Context, p domain.Proof) (bool, error) {
	if p.Request == nil || len(p.Holds) == 0 {
		return false, nil
	}
	creds := b.credentials(ctx)
	if creds == nil {
		return false, fmt.Errorf("the %s source's credentials cannot be read to confirm its sender", b.door.Slug)
	}
	answer, err := b.call(ctx, p.Request, map[string]any{"credentials": creds})
	if err != nil {
		return false, err
	}
	tc := templateContext(b.body)
	tc.Values = map[string]any{"answer": answer}
	for _, c := range p.Holds {
		if !c.Holds(tc) {
			return false, nil
		}
	}
	return true, nil
}

// username is the bot's handle as its type's admission reads it; "" when the type names no way.
func (b botOf) username(ctx context.Context) string {
	name, err := b.handle(ctx)
	if err != nil {
		b.s.log.WarnContext(ctx, "The bot's handle cannot be read", "source_type", b.door.Slug, "error", err.Error())
	}
	return name
}

// handle asks the messenger for the bot's handle.
func (b botOf) handle(ctx context.Context) (string, error) {
	if b.door.Admission.Bot == nil || b.door.Admission.Bot.Request == nil {
		return "", nil
	}
	creds := b.credentials(ctx)
	if creds == nil {
		return "", errors.New("the source's credentials cannot be read")
	}
	answer, err := b.call(ctx, b.door.Admission.Bot.Request, map[string]any{"credentials": creds})
	if err != nil {
		return "", err
	}
	name, _ := domain.RenderFirst(b.door.Admission.Bot.Name, domain.TemplateContext{Values: map[string]any{"answer": answer}})
	return name, nil
}

// Seen marks the message of an admitted event as taken by the agent, where many people read the
// chat and the type names a way. The answer does not depend on it: a mark that fails is logged.
func (s *Service) Seen(ctx context.Context, ws scope.Workspace, e domain.Event, door Door) {
	from, ok := senderOf(door.Admission, e.Data)
	if !ok || from.private || door.Admission.SharedSeen == nil {
		return
	}
	bot := botOf{s: s, ws: ws, door: door, body: e.Data}
	creds := bot.credentials(ctx)
	if creds == nil {
		return
	}
	if _, err := bot.call(ctx, door.Admission.SharedSeen, map[string]any{"credentials": creds, "chat": from.chatID}); err != nil {
		s.log.WarnContext(ctx, "Could not mark a message as seen", "source_type", door.Slug, "event_id", e.ID, "error", err.Error())
	}
}

func (b botOf) reply(ctx context.Context, to sender, text string) {
	notice := b.door.Admission.Notice
	if !to.private && b.door.Admission.SharedNotice != nil {
		notice = b.door.Admission.SharedNotice
	}
	if notice == nil {
		b.s.log.ErrorContext(ctx, "The source type names no way to answer a sender", "source_type", b.door.Slug)
		return
	}
	creds := b.credentials(ctx)
	if creds == nil {
		return
	}
	values := map[string]any{"credentials": creds, "chat": to.chatID, "message": text}
	if _, err := b.call(ctx, notice, values); err != nil {
		b.s.log.WarnContext(ctx, "Could not answer a sender", "source_type", b.door.Slug, "error", err.Error())
	}
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
