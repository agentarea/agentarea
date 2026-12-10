import { describe, expect, it } from "vitest";
import { resolveDocumentLinks, resolveFromFolder } from "./doc-links";

describe("resolveFromFolder", () => {
  it("walks up and down from the file's folder", () => {
    expect(resolveFromFolder("wiki/topics", "../people/denis.md")).toBe(
      "wiki/people/denis.md"
    );
    expect(resolveFromFolder("wiki/topics", "./logistika.md")).toBe(
      "wiki/topics/logistika.md"
    );
    expect(resolveFromFolder("", "wiki/index.md")).toBe("wiki/index.md");
  });

  it("refuses a path above the root", () => {
    expect(resolveFromFolder("wiki", "../../etc.md")).toBeNull();
  });
});

describe("resolveDocumentLinks", () => {
  const page = "wiki/topics/treiding.md";

  it("rewrites relative links to paths from the root, keeping anchors", () => {
    expect(
      resolveDocumentLinks(
        "[Денис](../people/denis.md) и [биржа](birzha.md#lots)",
        page
      )
    ).toBe(
      "[Денис](wiki/people/denis.md) и [биржа](wiki/topics/birzha.md#lots)"
    );
  });

  it("leaves web links, absolute paths and anchors alone", () => {
    const md =
      "[a](https://x.ru/a.md) [b](/api/b.md) [c](#top) [d](mailto:a@b)";
    expect(resolveDocumentLinks(md, page)).toBe(md);
  });

  it("keeps only the text of a link that climbs above the root", () => {
    expect(resolveDocumentLinks("см. [схему](../../../x.md)", page)).toBe(
      "см. схему"
    );
  });
});
