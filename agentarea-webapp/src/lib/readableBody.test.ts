import { describe, expect, it } from "vitest";
import { htmlToText, readableBody } from "./readableBody";

describe("htmlToText", () => {
  it("keeps the words and the paragraphs, drops the markup", () => {
    expect(
      htmlToText(
        '<figure><img src="x.jpg" /></figure>\n<p class="a">Months after <a href="/x">OpenAI</a> said &#8220;no&#8221; &amp; more</p><p>Second</p>'
      )
    ).toBe("Months after OpenAI said “no” & more\n\nSecond");
  });

  it("leaves no tag behind when a removal joins the rest into one", () => {
    expect(htmlToText("<scr<script>x</script>ipt>alert(1)Hi")).not.toContain(
      "<"
    );
    expect(htmlToText("a <<b>script>x")).not.toContain("<");
  });

  it("drops scripts and styles with their contents", () => {
    expect(htmlToText("<style>p{}</style><script>x()</script>Hi")).toBe("Hi");
  });
});

describe("readableBody", () => {
  const rss = {
    id: "https://www.theverge.com/?p=1",
    title: "A headline",
    link: "https://www.theverge.com/a",
    author: "Richard Lawler",
    published: "2026-12-20T10:00:00Z",
    content: "<p>Body <b>text</b></p>",
    categories: ["AI", "Policy"],
    raw: { nested: true },
    empty: "",
  };

  it("lays out a body as values, then links, then texts", () => {
    expect(readableBody(rss, "A headline")).toEqual([
      { key: "author", kind: "value", text: "Richard Lawler" },
      { key: "published", kind: "value", text: "2026-12-20T10:00:00Z" },
      { key: "categories", kind: "value", text: "AI, Policy" },
      { key: "id", kind: "link", url: "https://www.theverge.com/?p=1" },
      { key: "link", kind: "link", url: "https://www.theverge.com/a" },
      { key: "content", kind: "text", text: "Body text" },
    ]);
  });

  it("leaves out what the header already says, empty values and nested objects", () => {
    const keys = readableBody(rss, "A headline")?.map((f) => f.key);
    expect(keys).not.toContain("title");
    expect(keys).not.toContain("empty");
    expect(keys).not.toContain("raw");
  });

  it("calls a long plain string a text", () => {
    const long = "word ".repeat(40).trim();
    expect(readableBody({ message: long }, null)).toEqual([
      { key: "message", kind: "text", text: long },
    ]);
  });

  it("has nothing to lay out for a body that is not an object", () => {
    expect(readableBody("plain", null)).toBeNull();
    expect(readableBody([1, 2], null)).toBeNull();
    expect(readableBody({ raw: { a: 1 } }, null)).toBeNull();
  });
});
