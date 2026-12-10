import { describe, expect, it } from "vitest";
import { isZip, packageKind, slideParts, slideText } from "./file-kind";

describe("package detection", () => {
  it("knows a ZIP by its first bytes", () => {
    expect(isZip(new Uint8Array([0x50, 0x4b, 0x03, 0x04, 0x14]))).toBe(true);
    expect(isZip(new Uint8Array([0x50, 0x4b, 0x05, 0x06]))).toBe(true);
    expect(isZip(new TextEncoder().encode("PK is text"))).toBe(false);
  });

  it("names the Office package by its main part, else an archive", () => {
    expect(packageKind(["[Content_Types].xml", "word/document.xml"])).toBe(
      "docx"
    );
    expect(packageKind(["xl/workbook.xml", "xl/worksheets/sheet1.xml"])).toBe(
      "xlsx"
    );
    expect(packageKind(["ppt/presentation.xml"])).toBe("pptx");
    expect(packageKind(["photos/1.jpg", "readme.txt"])).toBe("archive");
  });
});

describe("slides", () => {
  it("orders slide parts by number, not by name", () => {
    expect(
      slideParts([
        "ppt/slides/slide10.xml",
        "ppt/slides/_rels/slide1.xml.rels",
        "ppt/slides/slide2.xml",
        "ppt/slides/slide1.xml",
      ])
    ).toEqual([
      "ppt/slides/slide1.xml",
      "ppt/slides/slide2.xml",
      "ppt/slides/slide10.xml",
    ]);
  });

  it("joins the runs of a paragraph and decodes entities", () => {
    const xml =
      '<p:sp><a:p><a:r><a:t>План &amp; </a:t></a:r><a:r><a:t xml:space="preserve">факт</a:t></a:r></a:p>' +
      "<a:p><a:r><a:t>  </a:t></a:r></a:p><a:p><a:t>&lt;14.12&gt; &#8212; итог</a:t></a:p></p:sp>";
    expect(slideText(xml)).toEqual(["План & факт", "<14.12> — итог"]);
  });
});
