package replies

import (
	"regexp"
	"strconv"
	"strings"
)

// An agent answers in Markdown; each chat writes formatting its own way. The answer is read once
// into blocks and inlines, and a Flavour writes them in its chat's markup.

// Block is one block of a Markdown text.
type Block interface{ block() }

// Inline is one run of a block's text.
type Inline interface{ inline() }

type (
	Paragraph struct{ Inlines []Inline }
	Heading   struct {
		Level   int
		Inlines []Inline
	}
	ListBlock struct {
		Ordered bool
		Start   int
		Items   [][]Block
	}
	QuoteBlock struct{ Blocks []Block }
	CodeBlock  struct{ Lang, Code string }
	RuleBlock  struct{}
)

func (Paragraph) block()  {}
func (Heading) block()    {}
func (ListBlock) block()  {}
func (QuoteBlock) block() {}
func (CodeBlock) block()  {}
func (RuleBlock) block()  {}

type (
	Text      string
	Strong    []Inline
	Emphasis  []Inline
	Strike    []Inline
	CodeSpan  string
	LineBreak struct{}
	Link      struct {
		Inlines []Inline
		URL     string
	}
)

func (Text) inline()      {}
func (Strong) inline()    {}
func (Emphasis) inline()  {}
func (Strike) inline()    {}
func (CodeSpan) inline()  {}
func (LineBreak) inline() {}
func (Link) inline()      {}

var (
	fenceRE    = regexp.MustCompile("^\\s{0,3}(```+|~~~+)\\s*([\\w+-]*)\\s*$")
	headingRE  = regexp.MustCompile(`^\s{0,3}(#{1,6})\s+(.*?)\s*#*\s*$`)
	ruleRE     = regexp.MustCompile(`^\s{0,3}([-*_])(\s*[-*_]){2,}\s*$`)
	bulletRE   = regexp.MustCompile(`^(\s*)([-*+•])\s+(.*)$`)
	orderedRE  = regexp.MustCompile(`^(\s*)(\d{1,9})[.)]\s+(.*)$`)
	quoteRE    = regexp.MustCompile(`^\s{0,3}>\s?(.*)$`)
	tableSepRE = regexp.MustCompile(`^\s*\|?\s*:?-{3,}:?\s*(\|\s*:?-{3,}:?\s*)*\|?\s*$`)
)

// ParseMarkdown reads the Markdown an agent writes: headings, lists, quotes, fenced code, rules,
// tables and paragraphs, with bold, italic, strikethrough, code and links inside them.
func ParseMarkdown(src string) []Block {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	return parseBlocks(lines)
}

func parseBlocks(lines []string) []Block {
	var out []Block
	for i := 0; i < len(lines); {
		line := lines[i]
		switch {
		case strings.TrimSpace(line) == "":
			i++
		case fenceRE.MatchString(line):
			m := fenceRE.FindStringSubmatch(line)
			fence := m[1]
			var code []string
			i++
			for i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), fence[:3]) {
				code = append(code, lines[i])
				i++
			}
			i++
			out = append(out, CodeBlock{Lang: m[2], Code: strings.Join(code, "\n")})
		case headingRE.MatchString(line):
			m := headingRE.FindStringSubmatch(line)
			out = append(out, Heading{Level: len(m[1]), Inlines: parseInlines(m[2])})
			i++
		case ruleRE.MatchString(line):
			out = append(out, RuleBlock{})
			i++
		case isTableStart(lines, i):
			var rows []string
			for i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), "|") {
				rows = append(rows, strings.TrimSpace(lines[i]))
				i++
			}
			out = append(out, CodeBlock{Code: strings.Join(rows, "\n")})
		case quoteRE.MatchString(line):
			var inner []string
			for i < len(lines) && quoteRE.MatchString(lines[i]) {
				inner = append(inner, quoteRE.FindStringSubmatch(lines[i])[1])
				i++
			}
			out = append(out, QuoteBlock{Blocks: parseBlocks(inner)})
		case bulletRE.MatchString(line) || orderedRE.MatchString(line):
			var list ListBlock
			list, i = parseList(lines, i)
			out = append(out, list)
		default:
			var para []string
			for i < len(lines) && strings.TrimSpace(lines[i]) != "" && !startsBlock(lines, i) {
				para = append(para, strings.TrimSpace(lines[i]))
				i++
			}
			if len(para) == 0 {
				para = append(para, strings.TrimSpace(lines[i]))
				i++
			}
			var inl []Inline
			for k, p := range para {
				if k > 0 {
					inl = append(inl, LineBreak{})
				}
				inl = append(inl, parseInlines(p)...)
			}
			out = append(out, Paragraph{Inlines: inl})
		}
	}
	return out
}

func startsBlock(lines []string, i int) bool {
	l := lines[i]
	return fenceRE.MatchString(l) || headingRE.MatchString(l) || ruleRE.MatchString(l) || quoteRE.MatchString(l) ||
		bulletRE.MatchString(l) || orderedRE.MatchString(l) || isTableStart(lines, i)
}

func isTableStart(lines []string, i int) bool {
	return strings.HasPrefix(strings.TrimSpace(lines[i]), "|") && i+1 < len(lines) && tableSepRE.MatchString(lines[i+1])
}

func indentOf(s string) int {
	n := 0
	for _, r := range s {
		switch r {
		case ' ':
			n++
		case '\t':
			n += 4
		default:
			return n
		}
	}
	return n
}

func listItem(line string) (indent int, ordered bool, number int, text string, ok bool) {
	if m := bulletRE.FindStringSubmatch(line); m != nil && !ruleRE.MatchString(line) {
		return indentOf(m[1]), false, 0, m[3], true
	}
	if m := orderedRE.FindStringSubmatch(line); m != nil {
		n, _ := strconv.Atoi(m[2])
		return indentOf(m[1]), true, n, m[3], true
	}
	return 0, false, 0, "", false
}

// parseList reads the list at lines[i] and the lines nested under it: an item's own lines are
// those indented past its marker until the next item at its level.
func parseList(lines []string, i int) (ListBlock, int) {
	indent, ordered, start, _, _ := listItem(lines[i])
	list := ListBlock{Ordered: ordered, Start: start}
	for i < len(lines) {
		ind, ord, _, text, ok := listItem(lines[i])
		if !ok || ind < indent || (ind == indent && ord != ordered) {
			break
		}
		if ind > indent {
			break
		}
		i++
		body := []string{text}
		for i < len(lines) {
			l := lines[i]
			if strings.TrimSpace(l) == "" {
				if i+1 < len(lines) && indentOf(lines[i+1]) > indent && strings.TrimSpace(lines[i+1]) != "" {
					body = append(body, "")
					i++
					continue
				}
				break
			}
			if indentOf(l) <= indent {
				if _, _, _, _, isItem := listItem(l); isItem || startsBlock(lines, i) {
					break
				}
			}
			body = append(body, dedent(l, indent+2))
			i++
		}
		list.Items = append(list.Items, itemBlocks(body))
	}
	return list, i
}

func dedent(s string, n int) string {
	for n > 0 && len(s) > 0 && (s[0] == ' ' || s[0] == '\t') {
		s = s[1:]
		n--
	}
	return s
}

// itemBlocks reads an item: its first line and any continuation lines are one paragraph, the
// rest blocks of their own.
func itemBlocks(body []string) []Block {
	first := []string{body[0]}
	k := 1
	for k < len(body) && strings.TrimSpace(body[k]) != "" && !startsBlock(body, k) {
		first = append(first, strings.TrimSpace(body[k]))
		k++
	}
	var inl []Inline
	for n, l := range first {
		if n > 0 {
			inl = append(inl, LineBreak{})
		}
		inl = append(inl, parseInlines(l)...)
	}
	out := []Block{Paragraph{Inlines: inl}}
	return append(out, parseBlocks(body[k:])...)
}

var urlRE = regexp.MustCompile(`^https?://[^\s<>]*[^\s<>.,;:!?)\]'"]`)

// parseInlines reads a line's emphasis, code, links and autolinks; a marker with no partner is text.
func parseInlines(s string) []Inline {
	var out []Inline
	var text strings.Builder
	flush := func() {
		if text.Len() > 0 {
			out = append(out, Text(text.String()))
			text.Reset()
		}
	}
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '\\' && i+1 < len(s) && strings.IndexByte("\\`*_~[]()<>#+-.!|{}", s[i+1]) >= 0:
			text.WriteByte(s[i+1])
			i += 2
			continue
		case c == '`':
			n := run(s, i, '`')
			if j := strings.Index(s[i+n:], s[i:i+n]); j >= 0 {
				flush()
				out = append(out, CodeSpan(strings.TrimSpace(s[i+n:i+n+j])))
				i += n + j + n
				continue
			}
		case c == '[':
			if label, url, n, ok := linkAt(s, i); ok {
				flush()
				out = append(out, Link{Inlines: parseInlines(label), URL: url})
				i += n
				continue
			}
		case c == '<':
			if j := strings.IndexByte(s[i:], '>'); j > 0 {
				if inner := s[i+1 : i+j]; urlRE.MatchString(inner) && urlRE.FindString(inner) == inner {
					flush()
					out = append(out, Link{Inlines: []Inline{Text(inner)}, URL: inner})
					i += j + 1
					continue
				}
			}
		case c == 'h' && (i == 0 || !isWord(s[i-1])):
			if u := urlRE.FindString(s[i:]); u != "" {
				flush()
				out = append(out, Link{Inlines: []Inline{Text(u)}, URL: u})
				i += len(u)
				continue
			}
		case c == '*' || c == '_' || c == '~':
			if node, n, ok := emphasisAt(s, i); ok {
				flush()
				out = append(out, node)
				i += n
				continue
			}
		}
		text.WriteByte(c)
		i++
	}
	flush()
	return out
}

func run(s string, i int, c byte) int {
	n := 0
	for i+n < len(s) && s[i+n] == c {
		n++
	}
	return n
}

func isWord(b byte) bool {
	return b == '_' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= 0x80
}

func isSpace(b byte) bool { return b == ' ' || b == '\t' || b == '\n' }

// emphasisAt is the emphasis opening at s[i]: ** or __ bold, * or _ italic, ~~ strikethrough. It
// opens before a non-space and closes after one; an underscore inside a word is text.
func emphasisAt(s string, i int) (Inline, int, bool) {
	c := s[i]
	n := run(s, i, c)
	var width int
	switch {
	case c == '~' && n >= 2:
		width = 2
	case c == '~':
		return nil, 0, false
	case n >= 2:
		width = 2
	default:
		width = 1
	}
	open := i + width
	if open >= len(s) || isSpace(s[open]) {
		return nil, 0, false
	}
	if c != '~' && width == 1 && i > 0 && isWord(s[i-1]) {
		return nil, 0, false
	}
	if c == '_' && i > 0 && isWord(s[i-1]) {
		return nil, 0, false
	}
	delim := s[i : i+width]
	for j := open + 1; j <= len(s)-width; j++ {
		if s[j:j+width] != delim || isSpace(s[j-1]) {
			continue
		}
		if width == 1 && j+1 < len(s) && s[j+1] == c {
			j++
			continue
		}
		if (c == '_' || width == 1) && c != '~' && j+width < len(s) && isWord(s[j+width]) {
			continue
		}
		inner := parseInlines(s[open:j])
		switch {
		case c == '~':
			return Strike(inner), j + width - i, true
		case width == 2:
			return Strong(inner), j + width - i, true
		default:
			return Emphasis(inner), j + width - i, true
		}
	}
	return nil, 0, false
}

// linkAt is the [label](url) at s[i]; the url may hold balanced parentheses.
func linkAt(s string, i int) (string, string, int, bool) {
	depth, j := 0, i
	for ; j < len(s); j++ {
		switch s[j] {
		case '\\':
			j++
		case '[':
			depth++
		case ']':
			depth--
		}
		if depth == 0 {
			break
		}
	}
	if j >= len(s) || j+1 >= len(s) || s[j+1] != '(' {
		return "", "", 0, false
	}
	label := s[i+1 : j]
	depth = 0
	k := j + 1
	for ; k < len(s); k++ {
		switch s[k] {
		case '(':
			depth++
		case ')':
			depth--
		case ' ':
			return "", "", 0, false
		}
		if depth == 0 {
			break
		}
	}
	if k >= len(s) {
		return "", "", 0, false
	}
	url := strings.TrimSuffix(strings.TrimPrefix(s[j+2:k], "<"), ">")
	if url == "" {
		return "", "", 0, false
	}
	return label, url, k + 1 - i, true
}
