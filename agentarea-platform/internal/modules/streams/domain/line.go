package domain

import (
	"html"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

// MaxLineTextRunes is the longest text a list row carries after its title.
const MaxLineTextRunes = 300

// Line is what a list says of an event without its body: a title, one line of text and who sent
// it by name. All of it was written by the sender. A nil field is one the event does not say.
type Line struct {
	Title  *string
	Text   *string
	Sender *string
}

// LineOf reads an event's line off the body it keeps; summary is the event's own one line and,
// where there is one, its title. A body stored as a file leaves the summary alone.
func LineOf(data map[string]any, summary *string) Line {
	body := obj(data["body"])
	if l, ok := alertLine(body); ok {
		return l
	}
	l := Line{Title: summary, Sender: chatSender(body)}
	from := body
	// A polled tool's answer keeps what it found in item, whose title says more than its text.
	if item := obj(body["item"]); len(item) > 0 {
		from = item
		if title := firstLine(from, MaxSummaryRunes, titleKeys()...); title != nil {
			l.Title = title
		}
	}
	if l.Title == nil {
		l.Title = firstLine(from, MaxSummaryRunes, append(titleKeys(), textKeys()...)...)
	}
	l.Text = firstLine(from, MaxLineTextRunes, textKeys()...)
	if l.Title != nil && l.Text != nil && strings.HasPrefix(*l.Title, *l.Text) {
		l.Text = nil
	}
	return l
}

func titleKeys() []string { return []string{"title", "subject", "name"} }

func textKeys() []string { return []string{"text", "body", "content", "description", "message"} }

// alertLine is the line of an alert group as Alertmanager and Grafana send it.
func alertLine(body map[string]any) (Line, bool) {
	labels := obj(body["commonLabels"])
	name := firstLine(labels, MaxSummaryRunes, "alertname")
	if name == nil {
		return Line{}, false
	}
	var where []string
	for _, k := range []string{"cluster", "namespace"} {
		if v := firstLine(labels, MaxSummaryRunes, k); v != nil {
			where = append(where, *v)
		}
	}
	title := *name
	if len(where) > 0 {
		title += " · " + strings.Join(where, " / ")
	}
	notes, one := obj(body["commonAnnotations"]), map[string]any{}
	if alerts, ok := body["alerts"].([]any); ok && len(alerts) > 0 {
		one = obj(obj(alerts[0])["annotations"])
	}
	l := Line{Title: oneLine(&title, MaxSummaryRunes)}
	for _, k := range []string{"summary", "description"} {
		for _, from := range []map[string]any{notes, one} {
			if l.Text == nil {
				l.Text = firstLine(from, MaxLineTextRunes, k)
			}
		}
	}
	return l, true
}

// chatSender is the name of who wrote a chat update's message, where the envelope's sender is an id.
func chatSender(body map[string]any) *string {
	for _, k := range []string{"message", "edited_message", "channel_post", "edited_channel_post"} {
		m := obj(body[k])
		for _, who := range []map[string]any{obj(m["from"]), obj(m["sender_chat"])} {
			first, _ := who["first_name"].(string)
			last, _ := who["last_name"].(string)
			full := first + " " + last
			if name := oneLine(&full, MaxSummaryRunes); name != nil {
				return name
			}
			if name := firstLine(who, MaxSummaryRunes, "title", "username"); name != nil {
				return name
			}
		}
	}
	return nil
}

var tagRE = regexp.MustCompile(`</?[a-zA-Z][^>]*>`)

// firstLine is the first of keys whose value is text that says something, on one line; of markup
// its words.
func firstLine(from map[string]any, limit int, keys ...string) *string {
	for _, k := range keys {
		if v, ok := from[k].(string); ok {
			if tagRE.MatchString(v) {
				v = html.UnescapeString(tagRE.ReplaceAllString(v, " "))
			}
			if s := oneLine(&v, limit); s != nil {
				return s
			}
		}
	}
	return nil
}

func obj(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

// SourceHost is the host of the address a poll source reads, off its configuration; "" when it
// names none. Only the host: the rest of the address may hold a key.
func SourceHost(config map[string]any) string {
	keys := make([]string, 0, len(config))
	for k := range config {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v, _ := config[k].(string)
		if u, err := url.Parse(v); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" {
			return u.Hostname()
		}
	}
	return ""
}
