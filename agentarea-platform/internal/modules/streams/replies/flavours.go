package replies

import (
	"strconv"
	"strings"
)

// Flavour is how one chat writes formatting: the renderer walks a Markdown text and asks the
// flavour for every piece. Text is the chat's escaping of plain text; every other method takes
// text already written in the flavour.
type Flavour interface {
	Text(s string) string
	Strong(s string) string
	Emphasis(s string) string
	Strike(s string) string
	Code(s string) string
	Pre(lang, code string) string
	// Link writes a link; label is already written, bare tells that it only repeats the URL.
	Link(label, url string, bare bool) string
	Heading(level int, text string) string
	// Item is the marker of a list item at depth (0 for the outer list); n numbers an ordered one.
	Item(depth int, ordered bool, n int) string
	Quote(line string) string
	Rule() string
	// Backslashed tells that the flavour escapes with backslashes, which a cut must not split.
	Backslashed() bool
}

// RenderMarkdown writes a Markdown text in the markup's flavour.
func RenderMarkdown(m Markup, md string) string {
	return renderBlocks(m.Flavour, ParseMarkdown(md), 0)
}

func renderBlocks(f Flavour, blocks []Block, depth int) string {
	parts := make([]string, 0, len(blocks))
	for _, b := range blocks {
		parts = append(parts, renderBlock(f, b, depth))
	}
	return strings.Join(parts, "\n\n")
}

func renderBlock(f Flavour, b Block, depth int) string {
	switch v := b.(type) {
	case Paragraph:
		return renderInlines(f, v.Inlines)
	case Heading:
		return f.Heading(v.Level, renderInlines(f, unbold(v.Inlines)))
	case CodeBlock:
		return f.Pre(v.Lang, v.Code)
	case RuleBlock:
		return f.Rule()
	case QuoteBlock:
		lines := strings.Split(renderBlocks(f, v.Blocks, depth), "\n")
		for i, l := range lines {
			lines[i] = f.Quote(l)
		}
		return strings.Join(lines, "\n")
	case ListBlock:
		items := make([]string, 0, len(v.Items))
		for i, item := range v.Items {
			marker := f.Item(depth, v.Ordered, v.Start+i)
			var body []string
			for k, ib := range item {
				if l, nested := ib.(ListBlock); nested && k > 0 {
					body = append(body, renderBlock(f, l, depth+1))
					continue
				}
				text := renderBlock(f, ib, depth+1)
				if k == 0 {
					text = marker + text
				}
				body = append(body, text)
			}
			items = append(items, strings.Join(body, "\n"))
		}
		return strings.Join(items, "\n")
	}
	return ""
}

func renderInlines(f Flavour, inl []Inline) string {
	var b strings.Builder
	for _, x := range inl {
		switch v := x.(type) {
		case Text:
			b.WriteString(f.Text(string(v)))
		case Strong:
			b.WriteString(f.Strong(renderInlines(f, v)))
		case Emphasis:
			b.WriteString(f.Emphasis(renderInlines(f, v)))
		case Strike:
			b.WriteString(f.Strike(renderInlines(f, v)))
		case CodeSpan:
			b.WriteString(f.Code(string(v)))
		case LineBreak:
			b.WriteString("\n")
		case Link:
			b.WriteString(f.Link(renderInlines(f, v.Inlines), v.URL, plainText(v.Inlines) == v.URL))
		}
	}
	return b.String()
}

func plainText(inl []Inline) string {
	var b strings.Builder
	for _, x := range inl {
		switch v := x.(type) {
		case Text:
			b.WriteString(string(v))
		case CodeSpan:
			b.WriteString(string(v))
		case Strong:
			b.WriteString(plainText(v))
		case Emphasis:
			b.WriteString(plainText(v))
		case Strike:
			b.WriteString(plainText(v))
		case Link:
			b.WriteString(plainText(v.Inlines))
		}
	}
	return b.String()
}

func nestedItem(depth int, outer, inner string) string {
	if depth == 0 {
		return outer
	}
	return strings.Repeat("    ", depth) + inner
}

// slackFlavour is Slack's mrkdwn: &, < and > are entities, links are <url|label>.
type slackFlavour struct{}

// slackEntities escapes the three characters Slack's mrkdwn reserves.
func slackEntities(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

func (slackFlavour) Text(s string) string     { return slackEntities(s) }
func (slackFlavour) Strong(s string) string   { return "*" + s + "*" }
func (slackFlavour) Emphasis(s string) string { return "_" + s + "_" }
func (slackFlavour) Strike(s string) string   { return "~" + s + "~" }
func (slackFlavour) Code(s string) string     { return "`" + slackEntities(s) + "`" }
func (slackFlavour) Pre(_, code string) string {
	return "```\n" + slackEntities(code) + "\n```"
}
func (slackFlavour) Link(label, url string, bare bool) string {
	url = slackEntities(url)
	if bare {
		return "<" + url + ">"
	}
	return "<" + url + "|" + label + ">"
}
func (slackFlavour) Heading(_ int, text string) string { return "*" + text + "*" }
func (slackFlavour) Item(depth int, ordered bool, n int) string {
	if ordered {
		return strings.Repeat("    ", depth) + strconv.Itoa(n) + ". "
	}
	return nestedItem(depth, "• ", "◦ ")
}
func (slackFlavour) Quote(line string) string { return "> " + line }
func (slackFlavour) Rule() string             { return "───" }
func (slackFlavour) Backslashed() bool        { return false }

// telegramFlavour is Telegram's MarkdownV2: every reserved character outside markup is escaped.
type telegramFlavour struct{}

const telegramReserved = "_*[]()~`>#+-=|{}.!\\"

func telegramEscape(s, reserved string) string {
	var b strings.Builder
	for _, r := range s {
		if strings.ContainsRune(reserved, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

func (telegramFlavour) Text(s string) string     { return telegramEscape(s, telegramReserved) }
func (telegramFlavour) Strong(s string) string   { return "*" + s + "*" }
func (telegramFlavour) Emphasis(s string) string { return "_" + s + "_" }
func (telegramFlavour) Strike(s string) string   { return "~" + s + "~" }
func (telegramFlavour) Code(s string) string     { return "`" + telegramEscape(s, "`\\") + "`" }
func (telegramFlavour) Pre(lang, code string) string {
	return "```" + lang + "\n" + telegramEscape(code, "`\\") + "\n```"
}
func (telegramFlavour) Link(label, url string, bare bool) string {
	if bare {
		return label
	}
	return "[" + label + "](" + telegramEscape(url, ")\\") + ")"
}
func (telegramFlavour) Heading(_ int, text string) string { return "*" + text + "*" }
func (telegramFlavour) Item(depth int, ordered bool, n int) string {
	if ordered {
		return strings.Repeat("    ", depth) + strconv.Itoa(n) + "\\. "
	}
	return nestedItem(depth, "• ", "◦ ")
}
func (telegramFlavour) Quote(line string) string { return ">" + line }
func (telegramFlavour) Rule() string             { return "───" }
func (telegramFlavour) Backslashed() bool        { return true }

// discordFlavour is Discord's Markdown; a link's URL is in angle brackets, so it embeds no preview.
type discordFlavour struct{}

func (discordFlavour) Text(s string) string     { return telegramEscape(s, "\\*_~`|") }
func (discordFlavour) Strong(s string) string   { return "**" + s + "**" }
func (discordFlavour) Emphasis(s string) string { return "*" + s + "*" }
func (discordFlavour) Strike(s string) string   { return "~~" + s + "~~" }
func (discordFlavour) Code(s string) string     { return "`" + s + "`" }
func (discordFlavour) Pre(lang, code string) string {
	return "```" + lang + "\n" + code + "\n```"
}
func (discordFlavour) Link(label, url string, bare bool) string {
	if bare {
		return "<" + url + ">"
	}
	return "[" + label + "](<" + url + ">)"
}
func (discordFlavour) Heading(level int, text string) string {
	return strings.Repeat("#", min(level, 3)) + " " + text
}
func (discordFlavour) Item(depth int, ordered bool, n int) string {
	if ordered {
		return strings.Repeat("  ", depth) + strconv.Itoa(n) + ". "
	}
	return strings.Repeat("  ", depth) + "- "
}
func (discordFlavour) Quote(line string) string { return "> " + line }
func (discordFlavour) Rule() string             { return "───" }
func (discordFlavour) Backslashed() bool        { return false }

// plainFlavour drops formatting; a link keeps its URL after its label.
type plainFlavour struct{}

func (plainFlavour) Text(s string) string           { return s }
func (plainFlavour) Strong(s string) string         { return s }
func (plainFlavour) Emphasis(s string) string       { return s }
func (plainFlavour) Strike(s string) string         { return s }
func (plainFlavour) Code(s string) string           { return s }
func (plainFlavour) Pre(_, code string) string      { return code }
func (plainFlavour) Heading(_ int, s string) string { return s }
func (plainFlavour) Link(label, url string, bare bool) string {
	if bare {
		return url
	}
	return label + " (" + url + ")"
}
func (plainFlavour) Item(depth int, ordered bool, n int) string {
	if ordered {
		return strings.Repeat("    ", depth) + strconv.Itoa(n) + ". "
	}
	return nestedItem(depth, "• ", "◦ ")
}
func (plainFlavour) Quote(line string) string { return "> " + line }
func (plainFlavour) Rule() string             { return "───" }
func (plainFlavour) Backslashed() bool        { return false }

// unbold drops the bold inside a heading, which every chat already shows bold or as a heading.
func unbold(in []Inline) []Inline {
	out := make([]Inline, 0, len(in))
	for _, x := range in {
		switch v := x.(type) {
		case Strong:
			out = append(out, unbold(v)...)
		case Emphasis:
			out = append(out, Emphasis(unbold(v)))
		case Strike:
			out = append(out, Strike(unbold(v)))
		case Link:
			out = append(out, Link{Inlines: unbold(v.Inlines), URL: v.URL})
		default:
			out = append(out, x)
		}
	}
	return out
}
