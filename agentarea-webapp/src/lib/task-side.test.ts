import { describe, expect, it } from "vitest";
import { browserTab, fileTab, readSideTab } from "./task-side";

describe("readSideTab", () => {
  it("reads back what a tab was named, whatever its path holds", () => {
    expect(readSideTab(browserTab("c-1"))).toEqual({
      kind: "browser",
      connectionId: "c-1",
    });
    expect(readSideTab(fileTab("out/a: b.md"))).toEqual({
      kind: "file",
      path: "out/a: b.md",
    });
  });

  it("opens nothing for an address it does not know", () => {
    expect(readSideTab("browser")).toBeNull();
    expect(readSideTab("file:")).toBeNull();
    expect(readSideTab("page:x")).toBeNull();
  });
});
