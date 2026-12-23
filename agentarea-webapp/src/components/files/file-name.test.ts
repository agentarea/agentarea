import { describe, expect, it } from "vitest";
import { fileTitle, isFileName, retitledPath, untitledPath } from "./file-name";

describe("fileTitle", () => {
  it("drops the folder and the extension", () => {
    expect(fileTitle("wiki/people/Денис.md")).toBe("Денис");
    expect(fileTitle("notes.v2.md")).toBe("notes.v2");
    expect(fileTitle("README")).toBe("README");
    expect(fileTitle(".env")).toBe(".env");
  });
});

describe("retitledPath", () => {
  it("keeps the folder and the extension", () => {
    expect(retitledPath("wiki/a.md", "План на неделю")).toBe(
      "wiki/План на неделю.md"
    );
    expect(retitledPath("a.md", "  b  ")).toBe("b.md");
  });

  it("is null for an unchanged title", () => {
    expect(retitledPath("wiki/a.md", "a")).toBeNull();
    expect(retitledPath("wiki/a.md", " a ")).toBeNull();
  });

  it("is null for a title that cannot be a file name", () => {
    expect(retitledPath("a.md", "")).toBeNull();
    expect(retitledPath("a.md", "x/y")).toBeNull();
    expect(retitledPath("a", "..")).toBeNull();
  });
});

describe("isFileName", () => {
  it("rejects separators, dots and control characters", () => {
    expect(isFileName("ok.md")).toBe(true);
    expect(isFileName("a\\b")).toBe(false);
    expect(isFileName("a\tb")).toBe(false);
    expect(isFileName(".")).toBe(false);
  });
});

describe("untitledPath", () => {
  it("takes the first free name in the folder", () => {
    expect(untitledPath("", "Без названия", [])).toBe("Без названия.md");
    expect(
      untitledPath("wiki", "Без названия", [
        "wiki/Без названия.md",
        "wiki/Без названия 2.md",
        "Без названия 3.md",
      ])
    ).toBe("wiki/Без названия 3.md");
  });
});
