package replies_test

import (
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/replies"
)

func render(t *testing.T, flavour, md string) string {
	t.Helper()
	m, err := replies.MarkupNamed(flavour)
	if err != nil {
		t.Fatal(err)
	}
	return replies.RenderMarkdown(m, md)
}

func TestAnAnswerInMarkdownReadsAsEachChatWritesIt(t *testing.T) {
	answer := "## Plan\n\n" +
		"Three **things** I *can* do, see [AgentArea](https://agentarea.ai):\n\n" +
		"- **Answer** questions\n" +
		"- Run `shell` & read <files>\n" +
		"  - nested ~~old~~ step\n\n" +
		"1. first\n" +
		"2. second\n\n" +
		"> quoted line\n\n" +
		"```go\nfmt.Println(\"a*b\")\n```"
	for _, c := range []struct{ flavour, want string }{
		{"slack", "*Plan*\n\n" +
			"Three *things* I _can_ do, see <https://agentarea.ai|AgentArea>:\n\n" +
			"• *Answer* questions\n" +
			"• Run `shell` &amp; read &lt;files&gt;\n" +
			"    ◦ nested ~old~ step\n\n" +
			"1. first\n" +
			"2. second\n\n" +
			"> quoted line\n\n" +
			"```\nfmt.Println(\"a*b\")\n```"},
		{"telegram", "*Plan*\n\n" +
			"Three *things* I _can_ do, see [AgentArea](https://agentarea.ai):\n\n" +
			"• *Answer* questions\n" +
			"• Run `shell` & read <files\\>\n" +
			"    ◦ nested ~old~ step\n\n" +
			"1\\. first\n" +
			"2\\. second\n\n" +
			">quoted line\n\n" +
			"```go\nfmt.Println(\"a*b\")\n```"},
		{"discord", "## Plan\n\n" +
			"Three **things** I *can* do, see [AgentArea](<https://agentarea.ai>):\n\n" +
			"- **Answer** questions\n" +
			"- Run `shell` & read <files>\n" +
			"  - nested ~~old~~ step\n\n" +
			"1. first\n" +
			"2. second\n\n" +
			"> quoted line\n\n" +
			"```go\nfmt.Println(\"a*b\")\n```"},
		{"plain", "Plan\n\n" +
			"Three things I can do, see AgentArea (https://agentarea.ai):\n\n" +
			"• Answer questions\n" +
			"• Run shell & read <files>\n" +
			"    ◦ nested old step\n\n" +
			"1. first\n" +
			"2. second\n\n" +
			"> quoted line\n\n" +
			"fmt.Println(\"a*b\")"},
	} {
		if got := render(t, c.flavour, answer); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.flavour, got, c.want)
		}
	}
}

func TestTelegramEscapesWhatItsMarkupReserves(t *testing.T) {
	for _, c := range []struct{ md, want string }{
		{"1.5 (ok)!", `1\.5 \(ok\)\!`},
		{"a_b-c", `a\_b\-c`},
		{"**x.y**", `*x\.y*`},
		{"`a\\b`c`", "`a\\\\b`c\\`"},
		{"[t](https://x.io/a_(b))", `[t](https://x.io/a_(b\))`},
	} {
		if got := render(t, "telegram", c.md); got != c.want {
			t.Errorf("%q = %q want %q", c.md, got, c.want)
		}
	}
}

func TestMarkdownThatIsNotMarkupStaysText(t *testing.T) {
	for _, c := range []struct{ flavour, md, want string }{
		{"slack", "snake_case_name and 2*3*4", "snake_case_name and 2*3*4"},
		{"slack", "a ** b", "a ** b"},
		{"slack", "unclosed **bold", "unclosed **bold"},
		{"slack", "see https://agentarea.ai/x?a=1&b=2", "see <https://agentarea.ai/x?a=1&amp;b=2>"},
		{"slack", "[same](https://agentarea.ai)", "<https://agentarea.ai|same>"},
		{"slack", "<https://agentarea.ai>", "<https://agentarea.ai>"},
		{"plain", "[https://agentarea.ai](https://agentarea.ai)", "https://agentarea.ai"},
		{"slack", "line one\nline two", "line one\nline two"},
		{"slack", "\\*not bold\\*", "*not bold*"},
		{"slack", "", ""},
	} {
		if got := render(t, c.flavour, c.md); got != c.want {
			t.Errorf("%s %q = %q want %q", c.flavour, c.md, got, c.want)
		}
	}
}

func TestATableBecomesAMonospaceBlockAChatCanShow(t *testing.T) {
	md := "| a | b |\n|---|---|\n| 1 | 2 |"
	if got := render(t, "slack", md); got != "```\n| a | b |\n|---|---|\n| 1 | 2 |\n```" {
		t.Fatalf("table = %q", got)
	}
}

func TestABoldHeadingIsBoldOnce(t *testing.T) {
	for _, c := range []struct{ flavour, want string }{
		{"slack", "*Title and more*"},
		{"telegram", "*Title and more*"},
		{"discord", "## Title and more"},
		{"plain", "Title and more"},
	} {
		m, err := replies.MarkupNamed(c.flavour)
		if err != nil {
			t.Fatal(err)
		}
		if got := replies.RenderMarkdown(m, "## **Title** and more"); got != c.want {
			t.Errorf("%s: %q want %q", c.flavour, got, c.want)
		}
	}
}
