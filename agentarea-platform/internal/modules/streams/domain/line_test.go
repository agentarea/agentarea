package domain

import (
	"strings"
	"testing"
)

func said(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return *p
}

func TestLineOf(t *testing.T) {
	summary := func(s string) *string { return &s }
	cases := map[string]struct {
		body                any
		summary             *string
		title, text, sender string
	}{
		"an alert group names its alert, where it is and what is wrong": {
			body: map[string]any{"status": "firing", "commonLabels": map[string]any{"alertname": "DiskFull", "cluster": "eu", "namespace": "db"},
				"commonAnnotations": map[string]any{"summary": "db-1 is 91% full"}},
			summary: summary("Webhook"), title: "DiskFull · eu / db", text: "db-1 is 91% full", sender: "<nil>",
		},
		"an alert group without common annotations speaks through its first alert": {
			body: map[string]any{"commonLabels": map[string]any{"alertname": "Slow"},
				"alerts": []any{map[string]any{"annotations": map[string]any{"description": "p99 is\n4 s"}}}},
			title: "Slow", text: "p99 is 4 s", sender: "<nil>",
		},
		"a chat update names its author": {
			body:    map[string]any{"message": map[string]any{"from": map[string]any{"id": 7.0, "first_name": "Ann", "last_name": "Lee"}, "text": "hi"}},
			summary: summary("hi"), title: "hi", text: "<nil>", sender: "Ann Lee",
		},
		"a channel post is its channel's": {
			body:  map[string]any{"channel_post": map[string]any{"sender_chat": map[string]any{"title": "News"}}},
			title: "<nil>", text: "<nil>", sender: "News",
		},
		"a feed entry's markup is read as words": {
			body:    map[string]any{"title": "Post", "content": "<p>One &amp; <b>two</b></p>"},
			summary: summary("Post"), title: "Post", text: "One & two", sender: "<nil>",
		},
		"what a polled tool found is titled by its title, not its text": {
			body:    map[string]any{"item": map[string]any{"title": "Export is broken", "text": "Nothing happens"}},
			summary: summary("Nothing happens"), title: "Export is broken", text: "Nothing happens", sender: "<nil>",
		},
		"a text said by the title is not said twice": {
			body: map[string]any{"text": "Deploy failed"}, title: "Deploy failed", text: "<nil>", sender: "<nil>",
		},
		"a stored body leaves the summary alone": {body: nil, summary: summary("Report"), title: "Report", text: "<nil>", sender: "<nil>"},
		"a list says nothing":                    {body: []any{"x"}, title: "<nil>", text: "<nil>", sender: "<nil>"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			l := LineOf(map[string]any{"body": c.body}, c.summary)
			if said(l.Title) != c.title || said(l.Text) != c.text || said(l.Sender) != c.sender {
				t.Fatalf("title %q text %q sender %q", said(l.Title), said(l.Text), said(l.Sender))
			}
		})
	}
	long := LineOf(map[string]any{"body": map[string]any{"title": "x", "text": strings.Repeat("я", 1000)}}, nil)
	if n := len([]rune(*long.Text)); n != MaxLineTextRunes {
		t.Fatalf("text of %d runes", n)
	}
}

func TestSourceHostIsOnlyTheHost(t *testing.T) {
	for in, want := range map[string]string{"https://user:pw@news.example/rss?key=s": "news.example", "imap.example": "", "ftp://x.example": "", "": ""} { // pragma: allowlist secret
		if got := SourceHost(map[string]any{"interval": 5.0, "url": in}); got != want {
			t.Errorf("SourceHost(%q) = %q, want %q", in, got, want)
		}
	}
}
