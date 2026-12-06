package domain

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Condition is one test of an event: its Value template rendered, then compared one way: Equals
// another rendered template, In a list, Contains a rendered template, or Present at all.
type Condition struct {
	Value    string   `json:"value"`
	Equals   *string  `json:"equals,omitempty"`
	In       []string `json:"in,omitempty"`
	Contains *string  `json:"contains,omitempty"`
	Present  *bool    `json:"present,omitempty"`
}

// UnmarshalJSON refuses extra keys and a condition that does not name exactly one test.
func (c *Condition) UnmarshalJSON(b []byte) error {
	type plain Condition
	var p plain
	if err := strict(b, &p); err != nil {
		return err
	}
	if p.Value == "" {
		return &ValidationError{Msg: "condition.value: Field required"}
	}
	tests := 0
	for _, set := range []bool{p.Equals != nil, p.In != nil, p.Contains != nil, p.Present != nil} {
		if set {
			tests++
		}
	}
	if tests != 1 {
		return &ValidationError{Msg: "condition: name exactly one of equals, in, contains, present"}
	}
	*c = Condition(p)
	return nil
}

// Holds is whether the event passes the test; a value that cannot be rendered is absent.
func (c Condition) Holds(tc TemplateContext) bool {
	v, ok := Render(c.Value, tc)
	if c.Present != nil {
		return (ok && v != "") == *c.Present
	}
	if !ok {
		return false
	}
	switch {
	case c.Equals != nil:
		want, ok := Render(*c.Equals, tc)
		return ok && v == want
	case c.Contains != nil:
		part, ok := Render(*c.Contains, tc)
		return ok && part != "" && strings.Contains(v, part)
	}
	for _, x := range c.In {
		if v == x {
			return true
		}
	}
	return false
}

// AnyOf is a list of conditions that holds when one of them does.
type AnyOf []Condition

func (a AnyOf) Holds(tc TemplateContext) bool {
	for _, c := range a {
		if c.Holds(tc) {
			return true
		}
	}
	return false
}

// Turn is what an event is to the conversation a chat holds with its agent.
type Turn int

const (
	// TurnEcho is the source's own app speaking: the agent's reply coming back.
	TurnEcho Turn = iota
	// TurnIgnored is not a turn at all: a join, an edit, a channel notice.
	TurnIgnored
	// TurnOpens addresses the agent: it may start a conversation.
	TurnOpens
	// TurnFollows reaches the agent only inside a conversation already open in its session.
	TurnFollows
)

func (t Turn) String() string {
	return [...]string{"echo", "ignored", "opens", "follows"}[t]
}

// Conversation is how a chat source's events take turns with the agent: which are the agent's own
// replies coming back, which are no turn, which address the agent, which are a bot's, and how
// many bot turns in a row the agent answers before it waits for a person. An entry with no
// openers lets every turn open a conversation.
type Conversation struct {
	Echo     AnyOf `json:"echo"`
	Ignore   AnyOf `json:"ignore"`
	Opens    AnyOf `json:"opens"`
	Bot      AnyOf `json:"bot"`
	BotTurns int   `json:"bot_turns"`
}

// UnmarshalJSON refuses extra keys and a negative bot_turns.
func (c *Conversation) UnmarshalJSON(b []byte) error {
	type plain Conversation
	var p plain
	if err := strict(b, &p); err != nil {
		return err
	}
	if p.BotTurns < 0 {
		return &ValidationError{Msg: "conversation.bot_turns: must not be negative"}
	}
	*c = Conversation(p)
	return nil
}

// Turn is what the event is to the conversation.
func (c Conversation) Turn(tc TemplateContext) Turn {
	switch {
	case c.Echo.Holds(tc):
		return TurnEcho
	case c.Ignore.Holds(tc):
		return TurnIgnored
	case len(c.Opens) == 0 || c.Opens.Holds(tc):
		return TurnOpens
	}
	return TurnFollows
}

// ByBot is whether a bot wrote the event.
func (c Conversation) ByBot(tc TemplateContext) bool { return c.Bot.Holds(tc) }

// EventContext is the template context of a recorded event's body and headers.
func EventContext(data map[string]any) TemplateContext {
	headers := map[string]string{}
	if raw, ok := data["headers"].(map[string]any); ok {
		for k, v := range raw {
			if s, ok := v.(string); ok {
				headers[k] = s
			}
		}
	}
	return TemplateContext{Body: data["body"], Headers: headers}
}

var _ json.Unmarshaler = (*Conversation)(nil)

// History reads the earlier events of the event's session, newest first.
type History func() ([]TemplateContext, error)

// turnRule is one link of the conversation gate: a refusal, or "" to pass the event on.
type turnRule func(g *turnGate) (string, error)

type turnGate struct {
	c          Conversation
	event      TemplateContext
	turn       Turn
	conversing bool
	read       History
	history    []TemplateContext
	loaded     bool
}

func (g *turnGate) earlier() ([]TemplateContext, error) {
	if !g.loaded {
		h, err := g.read()
		if err != nil {
			return nil, err
		}
		g.history, g.loaded = h, true
	}
	return g.history, nil
}

// Refusal is why the event takes no turn with the agent, "" when it does. The agent's own reply
// coming back is refused for every trigger; the other rules hold only for a trigger that holds a
// conversation (conversing): no turn at all, a turn that addresses no one in a session with no
// conversation open, and a bot past the bot turns in a row the agent answers.
func (c Conversation) Refusal(event TemplateContext, conversing bool, history History) (string, error) {
	g := &turnGate{c: c, event: event, turn: c.Turn(event), conversing: conversing, read: history}
	// The conversation gate in order: the first refusal stops the event.
	for _, rule := range []turnRule{refuseEcho, refuseNonTurn, refuseUnaddressed, refuseBotRun} {
		if refusal, err := rule(g); refusal != "" || err != nil {
			return refusal, err
		}
	}
	return "", nil
}

func refuseEcho(g *turnGate) (string, error) {
	if g.turn == TurnEcho {
		return "the source's own app wrote it: the agent's reply coming back", nil
	}
	return "", nil
}

func refuseNonTurn(g *turnGate) (string, error) {
	if g.conversing && g.turn == TurnIgnored {
		return "not a turn of a conversation", nil
	}
	return "", nil
}

func refuseUnaddressed(g *turnGate) (string, error) {
	if !g.conversing || g.turn != TurnFollows {
		return "", nil
	}
	earlier, err := g.earlier()
	if err != nil {
		return "", err
	}
	for _, e := range earlier {
		if g.c.Turn(e) == TurnOpens {
			return "", nil
		}
	}
	return "it does not address the agent and no conversation is open in its session", nil
}

func refuseBotRun(g *turnGate) (string, error) {
	if !g.conversing || g.c.BotTurns == 0 || !g.c.ByBot(g.event) {
		return "", nil
	}
	earlier, err := g.earlier()
	if err != nil {
		return "", err
	}
	run := 1
	for _, e := range earlier {
		switch {
		case g.c.Turn(e) == TurnEcho || g.c.Turn(e) == TurnIgnored:
			continue
		case g.c.ByBot(e):
			run++
			continue
		}
		break
	}
	if run > g.c.BotTurns {
		return fmt.Sprintf("bot turn %d in a row; the agent answers %d before a person writes", run, g.c.BotTurns), nil
	}
	return "", nil
}
