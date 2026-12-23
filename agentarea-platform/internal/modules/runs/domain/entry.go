package domain

import (
	"encoding/json"
	"slices"
	"time"
)

// Task log row kinds (task_conversation_entries.kind).
const (
	KindMessage    = "message"
	KindCompaction = "compaction"
	KindEvent      = "event"
)

// BodyOffloadBytes is the UTF-8 size above which a row body is stored by reference.
const BodyOffloadBytes = 64 * 1024

// ToolCallsRef names, in a row's meta, the reference of tool calls stored outside it.
const ToolCallsRef = "tool_calls_ref"

// MetaContext names, in a person's message's meta, what the agent is told with the message and the
// person did not write.
const MetaContext = "context"

// ToolCall is one call a model turn asked for; Arguments is the model's JSON text.
type ToolCall struct {
	ID        string
	Name      string
	Arguments string
}

// ImageRef is an image kept with the task's offloaded context.
type ImageRef struct {
	ID       string `json:"id"`
	MimeType string `json:"mime_type"`
	Size     int64  `json:"size"`
	Width    int    `json:"width,omitempty"`
	Height   int    `json:"height,omitempty"`
	// Pages is a PDF's page count; a PDF is sent as a file, not an image.
	Pages int `json:"pages,omitempty"`
}

// Entry is one row of a task's log (ConversationEntry).
type Entry struct {
	Seq         int64
	EventID     string
	Kind        string
	Role        string
	Content     string
	ToolCalls   []ToolCall
	ToolCallID  string
	Name        string
	Attachments []ImageRef
	Meta        map[string]any
	Iteration   *int
	ExecutionID string
	OccurredAt  *time.Time
	BodyRef     string
}

type wireFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type wireToolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function wireFunction `json:"function"`
}

// ToolCallsJSON is tool calls as the log stores them, in the OpenAI shape.
func ToolCallsJSON(calls []ToolCall) []any {
	if calls == nil {
		return nil
	}
	out := make([]any, 0, len(calls))
	for _, c := range calls {
		out = append(out, map[string]any{
			"id": c.ID, "type": "function",
			"function": map[string]any{"name": c.Name, "arguments": c.Arguments},
		})
	}
	return out
}

// ParseToolCalls reads stored tool calls; a call without an id or function is kept with what it has.
func ParseToolCalls(raw []byte) ([]ToolCall, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var wire []wireToolCall
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil, err
	}
	out := make([]ToolCall, 0, len(wire))
	for _, w := range wire {
		out = append(out, ToolCall{ID: w.ID, Name: w.Function.Name, Arguments: w.Function.Arguments})
	}
	return out, nil
}

// AnsweredMessages keeps the entries a chat model accepts in order: a tool
// result only as the answer to a call of the assistant turn right before it,
// and a turn only with every call answered.
func AnsweredMessages(entries []Entry) []Entry {
	var valid []Entry
	open := map[string]bool{}
	turnStart := 0
	for _, e := range entries {
		if e.Role == "tool" {
			if open[e.ToolCallID] {
				valid = append(valid, e)
				delete(open, e.ToolCallID)
			}
			continue
		}
		if len(open) > 0 {
			valid = valid[:turnStart]
			open = map[string]bool{}
		}
		if e.Role == "assistant" && len(e.ToolCalls) > 0 {
			ids := map[string]bool{}
			complete := true
			for _, c := range e.ToolCalls {
				if c.ID == "" {
					complete = false
					break
				}
				ids[c.ID] = true
			}
			if !complete {
				continue
			}
			open = ids
			turnStart = len(valid)
		}
		valid = append(valid, e)
	}
	if len(open) > 0 {
		valid = valid[:turnStart]
	}
	return valid
}

// ModelWindow is what the model sees: the latest system prompt, the run's
// first user message (the task, kept word for word once a compaction would
// otherwise summarize it), the latest compaction, the answered messages after
// it. Event rows never enter.
func ModelWindow(entries []Entry) []Entry {
	var ordered []Entry
	for _, e := range entries {
		if e.Kind == KindMessage || e.Kind == KindCompaction {
			ordered = append(ordered, e)
		}
	}
	slices.SortStableFunc(ordered, func(a, b Entry) int {
		switch {
		case a.Seq < b.Seq:
			return -1
		case a.Seq > b.Seq:
			return 1
		}
		return 0
	})
	var system, compaction *Entry
	for i := range ordered {
		if ordered[i].Kind == KindMessage && ordered[i].Role == "system" {
			system = &ordered[i]
		}
	}
	for i := len(ordered) - 1; i >= 0; i-- {
		if ordered[i].Kind == KindCompaction {
			compaction = &ordered[i]
			break
		}
	}
	start := int64(-1)
	if compaction != nil {
		start = compaction.Seq
	}
	var rest []Entry
	for _, e := range ordered {
		if e.Kind == KindMessage && e.Seq > start && e.Role != "system" {
			rest = append(rest, e)
		}
	}
	var head []Entry
	if system != nil {
		head = append(head, *system)
	}
	if first := PinnedFirstMessage(ordered); first != nil && first.Seq <= start {
		head = append(head, *first)
	}
	if compaction != nil {
		head = append(head, *compaction)
	}
	return append(head, AnsweredMessages(rest)...)
}

// ToolBody reports a field of tool.call and tool.result that carries a call's
// body: its arguments, its output and what an MCP App renders of it. The body
// lives in the run's messages and is read with the task's authority; an event
// carries the call's header.
func ToolBody(key string) bool {
	return key == "arguments" || key == "result" || key == "structured_content"
}

// FeedEvent is a log row as the task feed shows it: an event row is its event
// (a tool call's header, without its body), a person's message is
// message.received; every other row is left out.
func FeedEvent(e Entry) (string, map[string]any, bool) {
	switch {
	case e.Kind == KindEvent:
		data := make(map[string]any, len(e.Meta))
		for k, v := range e.Meta {
			data[k] = v
		}
		if e.Name == EventToolCall || e.Name == EventToolResult {
			for k := range data {
				if ToolBody(k) {
					delete(data, k)
				}
			}
		}
		return e.Name, data, e.Name != ""
	case e.Kind == KindMessage && e.Role == "user":
		attachments := []any{}
		for _, a := range e.Attachments {
			attachments = append(attachments, map[string]any{"id": a.ID, "mime_type": a.MimeType, "size": a.Size})
		}
		data := map[string]any{
			"content": e.Content, "attachments": attachments,
			"iteration": intOrNil(e.Iteration), "execution_id": strOrNil(e.ExecutionID),
		}
		if e.BodyRef != "" {
			data["content_stored_separately"] = true
		}
		for _, k := range []string{"sender", MetaContext} {
			if v, ok := e.Meta[k]; ok {
				data[k] = v
			}
		}
		return EventMessageReceived, data, true
	}
	return "", nil, false
}

// Recallable reports the types the task log keeps: every stored event type.
func Recallable(t string) bool { return KnownEventType(t) && !LiveOnly(t) }

func intOrNil(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}

func strOrNil(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// PinnedFirstMessageMaxTokens bounds the first user message a window keeps word for
// word: a larger one (a pasted spec) is summarized like the rest, or every compaction
// would have to leave it whole and the run would run out of window.
const PinnedFirstMessageMaxTokens = 2000

// PinnedFirstMessage is the run's first user message when the window keeps it word
// for word; nil without one, or when it is past PinnedFirstMessageMaxTokens.
func PinnedFirstMessage(entries []Entry) *Entry {
	first := FirstUserMessage(entries)
	if first == nil || EstimateTokens(first.Content) > PinnedFirstMessageMaxTokens {
		return nil
	}
	return first
}

// FirstUserMessage is the run's first user message among entries, nil without one.
func FirstUserMessage(entries []Entry) *Entry {
	var first *Entry
	for i := range entries {
		e := &entries[i]
		if e.Kind == KindMessage && e.Role == "user" && (first == nil || e.Seq < first.Seq) {
			first = e
		}
	}
	return first
}
