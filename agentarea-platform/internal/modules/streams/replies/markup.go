package replies

import (
	"fmt"
	"strings"
)

// Event is a task event as a sender sees it (the delivery-side payload).
type Event struct {
	Type      string
	ID        string
	TaskID    string
	Timestamp string
	// Seq is the event's place in its task's feed; nil when the publisher gave none.
	Seq  *int64
	Data map[string]any
}

// Markup is how a chat writes formatting (its Flavour) and which emoji it reads (markup.py
// MarkupFlavor).
type Markup struct {
	Flavour Flavour
	Emojis  map[string]string
}

func colonEmojis() map[string]string {
	return map[string]string{
		"check": ":white_check_mark:", "cross": ":x:", "stop": ":no_entry_sign:", "question": ":question:",
		"hourglass": ":hourglass_flowing_sand:", "wrench": ":wrench:", "robot": ":robot_face:", "info": ":information_source:",
	}
}

func unicodeEmojis() map[string]string {
	return map[string]string{
		"check": "✅", "cross": "❌", "stop": "⛔", "question": "❓",
		"hourglass": "⏳", "wrench": "\U0001f527", "robot": "\U0001f916", "info": "ℹ️",
	}
}

// MarkupNamed is the flavour a reply block's markup names.
func MarkupNamed(name string) (Markup, error) {
	switch name {
	case "slack":
		return Markup{Flavour: slackFlavour{}, Emojis: colonEmojis()}, nil
	case "discord":
		return Markup{Flavour: discordFlavour{}, Emojis: unicodeEmojis()}, nil
	case "telegram":
		return Markup{Flavour: telegramFlavour{}, Emojis: unicodeEmojis()}, nil
	case "plain":
		return Markup{Flavour: plainFlavour{}, Emojis: unicodeEmojis()}, nil
	}
	return Markup{}, fatalf("unknown reply markup %q", name)
}

func (m Markup) esc(s string) string    { return m.Flavour.Text(s) }
func (m Markup) bold(s string) string   { return m.Flavour.Strong(m.esc(s)) }
func (m Markup) italic(s string) string { return m.Flavour.Emphasis(m.esc(s)) }
func (m Markup) quoted(s string) string { return m.Flavour.Quote(m.esc(s)) }

// notAccepted is why a task failed when its acceptance check let no result through, else "". The
// check's notes are its team's rules, and a channel's reader may be the team's customer: they
// are on the task, not in the reply.
func notAccepted(d map[string]any) string {
	switch d["failure_reason"] {
	case "acceptance_failed", "acceptance_unavailable":
		return "The result is not ready yet."
	}
	return ""
}

// failureText is what a reply says of a failed task.
func failureText(d map[string]any) string {
	if text := notAccepted(d); text != "" {
		return text
	}
	return pyStr(get(d, "error"), "Unknown error")
}

// FormatEvent is format_event: one task event as one chat line.
func FormatEvent(m Markup, e Event, presentation string) string {
	em := m.Emojis
	d := e.Data
	switch CanonicalType(e.Type) {
	case "task.completed":
		return RenderMarkdown(m, pyStr(firstTruthy(d, "final_response", "result"), ""))
	case "task.failed":
		return fmt.Sprintf("%s %s — %s", em["cross"], m.bold("Failed"), m.esc(failureText(d)))
	case "task.cancelled":
		return em["stop"] + " " + m.esc("Task was cancelled.")
	case "approval.requested":
		return fmt.Sprintf("%s %s\n%s", em["question"], m.bold("Needs your input:"), m.quoted(pyStr(get(d, "question"), "Approval needed")))
	case "approval.decided":
		switch d["approved"] {
		case true:
			return em["check"] + " " + m.esc("Approved, continuing...")
		case false:
			reason := ""
			if c := d["comment"]; truthy(c) {
				reason = " — " + m.esc(pyStr(c, ""))
			}
			return fmt.Sprintf("%s %s%s", em["stop"], m.bold("Denied"), reason)
		}
		return em["info"] + " " + m.esc("Approval resolved.")
	}
	if presentation == Concise {
		switch CanonicalType(e.Type) {
		case "task.started", "command.received":
			return em["hourglass"] + " " + m.esc("Working on it...")
		case "tool.call":
			return em["hourglass"] + " " + m.esc(toolLine(d)+"…")
		case "llm.call.completed":
			said := saidBeforeTools(d)
			if said == "" {
				return ""
			}
			return em["hourglass"] + " " + RenderMarkdown(m, said)
		case "delegation.started", "delegation.completed":
			action := "Received from"
			switch {
			case CanonicalType(e.Type) == "delegation.completed":
			case d["remote"] == true:
				action = "Asking"
			default:
				action = "Delegating to"
			}
			name := pyStr(firstTruthy(d, "target_agent_name", "agent_name", "tool_name"), "sub-agent")
			return fmt.Sprintf("%s %s %s", em["robot"], action, m.italic(name))
		}
	}
	return em["info"] + " " + m.esc(e.Type)
}

// sayingLimit is how much of what the agent says before its tool calls a chat shows.
const sayingLimit = 300

// saidBeforeTools is the sentence the agent wrote beside its tool calls, "" when the turn calls no
// tool but the one that ends the run, or says nothing.
func saidBeforeTools(d map[string]any) string {
	works := false
	calls, _ := d["tool_calls"].([]any)
	for _, c := range calls {
		call, _ := c.(map[string]any)
		function, _ := call["function"].(map[string]any)
		if name, _ := function["name"].(string); name != "" && name != "completion" {
			works = true
		}
	}
	text, _ := d["content"].(string)
	if !works {
		return ""
	}
	text, _, _ = strings.Cut(strings.TrimSpace(text), "\n\n")
	text = strings.Join(strings.Fields(text), " ")
	if r := []rune(text); len(r) > sayingLimit {
		text = strings.TrimSpace(string(r[:sayingLimit])) + "…"
	}
	return text
}

// toolLine is a tool call in a person's words: the tool's title, else its name read as words,
// after the connection it belongs to.
func toolLine(d map[string]any) string {
	if title, _ := d["title"].(string); title != "" {
		return title
	}
	name := pyStr(get(d, "tool_name"), "tool")
	from := ""
	if rest, ok := strings.CutPrefix(name, "mcp__"); ok {
		if connection, tool, ok := strings.Cut(rest, "__"); ok {
			from, name = strings.ReplaceAll(connection, "_", " ")+": ", tool
		}
	}
	name = strings.TrimSpace(strings.ReplaceAll(name, "_", " "))
	if from == "" && name != "" {
		r := []rune(name)
		name = strings.ToUpper(string(r[0])) + string(r[1:])
	}
	return from + name
}

// Limited is limited: message cut to limit characters, saying so in the flavour's markup. A cut
// never leaves a lone escape character at its end, which would make the whole text unparseable.
func Limited(m Markup, message string, limit *int) string {
	r := []rune(message)
	if limit == nil || len(r) <= *limit {
		return message
	}
	suffix := "\n\n" + m.italic("(truncated)")
	keep := max(*limit-len([]rune(suffix)), 0)
	cut := r[:keep]
	if m.Flavour.Backslashed() {
		n := 0
		for i := len(cut) - 1; i >= 0 && cut[i] == '\\'; i-- {
			n++
		}
		if n%2 == 1 {
			cut = cut[:len(cut)-1]
		}
	}
	return string(cut) + suffix
}

// StripMarkup is the text without lightweight markdown and escape markers, for a plain resend.
func StripMarkup(text string) string {
	for _, marker := range []string{"\\", "*", "_", "`"} {
		text = strings.ReplaceAll(text, marker, "")
	}
	return text
}

func get(d map[string]any, k string) any { return d[k] }

// pyStr is str(d.get(k, def)), with a null value read as missing: a reply never says "None".
func pyStr(v any, def string) string {
	switch x := v.(type) {
	case nil:
		return def
	case string:
		return x
	case bool:
		if x {
			return "True"
		}
		return "False"
	}
	return fmt.Sprint(v)
}

func firstTruthy(d map[string]any, keys ...string) any {
	for _, k := range keys {
		if v := d[k]; truthy(v) {
			return v
		}
	}
	return nil
}

func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case string:
		return x != ""
	case bool:
		return x
	case float64:
		return x != 0
	case int:
		return x != 0
	case int64:
		return x != 0
	case map[string]any:
		return len(x) > 0
	case []any:
		return len(x) > 0
	}
	return true
}
