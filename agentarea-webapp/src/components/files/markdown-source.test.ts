import { describe, expect, it } from "vitest";
import {
  joinFrontmatter,
  relaxEscapes,
  splitFrontmatter,
} from "./markdown-source";

describe("splitFrontmatter", () => {
  it("takes the YAML block off the top and gives it back unchanged", () => {
    const text = "---\ntitle: Конкуренты\nupdated: 2026-12-14\n---\n# Обзор\n";
    const source = splitFrontmatter(text);
    expect(source).toEqual({
      frontmatter: "---\ntitle: Конкуренты\nupdated: 2026-12-14\n---\n",
      body: "# Обзор\n",
    });
    expect(joinFrontmatter(source)).toBe(text);
  });

  it("leaves a file without front matter whole", () => {
    expect(splitFrontmatter("# Title\n\n---\n\ntext\n")).toEqual({
      frontmatter: "",
      body: "# Title\n\n---\n\ntext\n",
    });
  });

  it("does not take a rule that is not on the first line", () => {
    expect(splitFrontmatter("\n---\na: 1\n---\n").frontmatter).toBe("");
  });

  it("keeps front matter that ends the file", () => {
    const source = splitFrontmatter("---\na: 1\n---");
    expect(source).toEqual({ frontmatter: "---\na: 1\n---", body: "" });
    expect(joinFrontmatter({ ...source, body: "text\n" })).toBe(
      "---\na: 1\n---\ntext\n"
    );
  });

  it("keeps CRLF line endings", () => {
    const text = "---\r\na: 1\r\n---\r\nbody\r\n";
    expect(joinFrontmatter(splitFrontmatter(text))).toBe(text);
  });
});

describe("relaxEscapes", () => {
  it("gives wiki links back their brackets", () => {
    expect(relaxEscapes("См. \\[\\[competitors]] и \\[\\[a b|c]]")).toBe(
      "См. [[competitors]] и [[a b|c]]"
    );
  });

  it("unescapes an underscore inside a word", () => {
    expect(relaxEscapes("report\\_final.md и отчёт\\_2")).toBe(
      "report_final.md и отчёт_2"
    );
  });

  it("keeps escapes that change how the text renders", () => {
    expect(relaxEscapes("\\_курсив\\_ и \\* и \\[link]")).toBe(
      "\\_курсив\\_ и \\* и \\[link]"
    );
  });
});
