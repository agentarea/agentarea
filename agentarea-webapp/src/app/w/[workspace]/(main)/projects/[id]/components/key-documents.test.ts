import { describe, expect, it } from "vitest";
import { keyDocuments, markdownTitle } from "./key-documents";

describe("keyDocuments", () => {
  it("picks the overview pages near the root, overview first", () => {
    expect(
      keyDocuments([
        "AGENTS.md",
        "raw/2026-11-02/notes.md",
        "wiki/log.md",
        "wiki/index.md",
        "wiki/overview.md",
        "wiki/people/denis.md",
        "state/board.json",
      ])
    ).toEqual(["wiki/overview.md", "wiki/index.md", "wiki/log.md"]);
  });

  it("takes a root README over pages in a folder", () => {
    expect(keyDocuments(["docs/plan.md", "README.md"])).toEqual([
      "README.md",
      "docs/plan.md",
    ]);
  });

  it("leaves out instructions written for agents", () => {
    expect(keyDocuments(["AGENTS.md", "CLAUDE.md"])).toEqual([]);
  });
});

describe("markdownTitle", () => {
  it("reads the first heading, past front matter", () => {
    expect(
      markdownTitle("---\ntitle: x\n---\n\nintro\n# Обзор проекта  \n## a")
    ).toBe("Обзор проекта");
  });

  it("is null without a heading", () => {
    expect(markdownTitle("just text")).toBeNull();
  });
});
