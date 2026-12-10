import { describe, expect, it } from "vitest";
import {
  columnIndex,
  formatSerialDate,
  parseDateStyles,
  parseSharedStrings,
  parseSheet,
  parseWorkbook,
} from "./sheet-reader";

describe("parseWorkbook", () => {
  it("lists sheets in workbook order with the part each one lives in", () => {
    const workbook =
      '<workbook><sheets><sheet name="Встречи" sheetId="1" r:id="rId2"/>' +
      '<sheet name="По &amp; дням" sheetId="2" r:id="rId1"/></sheets></workbook>';
    const rels =
      '<Relationships><Relationship Id="rId1" Type="x" Target="worksheets/sheet2.xml"/>' +
      '<Relationship Id="rId2" Type="x" Target="/xl/worksheets/sheet1.xml"/></Relationships>';
    expect(parseWorkbook(workbook, rels)).toEqual([
      { name: "Встречи", part: "xl/worksheets/sheet1.xml" },
      { name: "По & дням", part: "xl/worksheets/sheet2.xml" },
    ]);
  });
});

describe("parseSharedStrings", () => {
  it("joins the runs of a rich string", () => {
    const xml =
      "<sst><si><t>План</t></si><si><r><t>Москва: </t></r>" +
      '<r><rPr/><t xml:space="preserve">16:30</t></r></si></sst>';
    expect(parseSharedStrings(xml)).toEqual(["План", "Москва: 16:30"]);
  });
});

describe("parseDateStyles", () => {
  it("marks styles whose number format is a date, built in or custom", () => {
    const xml =
      '<styleSheet><numFmts><numFmt numFmtId="164" formatCode="dd/mm/yyyy"/>' +
      '<numFmt numFmtId="165" formatCode="#,##0.00&quot;р&quot;"/></numFmts>' +
      '<cellXfs><xf numFmtId="0"/><xf numFmtId="14"/><xf numFmtId="164"/>' +
      '<xf numFmtId="165"/></cellXfs></styleSheet>';
    expect(parseDateStyles(xml)).toEqual([false, true, true, false]);
  });
});

describe("cells", () => {
  it("turns a column reference into an index", () => {
    expect(columnIndex("A1")).toBe(0);
    expect(columnIndex("Z9")).toBe(25);
    expect(columnIndex("AB12")).toBe(27);
  });

  it("formats a serial day, with the time when there is one", () => {
    expect(formatSerialDate(46356)).toBe("30.11.2026");
    expect(formatSerialDate(46356.5)).toBe("30.11.2026 12:00");
  });

  it("reads strings, numbers, dates and booleans, keeping columns aligned", () => {
    const xml =
      "<worksheet><sheetData>" +
      '<row r="1"><c r="A1" t="s"><v>0</v></c><c r="C1" t="s"><v>1</v></c></row>' +
      '<row r="2"><c r="A2"/></row>' +
      '<row r="3"><c r="A3"><v>42</v></c><c r="B3" s="1"><v>46356</v></c>' +
      '<c r="C3" t="b"><v>1</v></c><c r="D3" t="inlineStr"><is><t>&lt;итог&gt;</t></is></c>' +
      '<c r="E3" t="str"><f>A3*2</f><v>84</v></c></row>' +
      "</sheetData></worksheet>";
    expect(parseSheet(xml, ["Дата", "Офис"], [false, true])).toEqual([
      ["Дата", "", "Офис"],
      ["42", "30.11.2026", "TRUE", "<итог>", "84"],
    ]);
  });
});
