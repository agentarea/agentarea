/** Read the cells of an .xlsx workbook from its XML parts.
 *
 * The parts are SpreadsheetML that Excel, LibreOffice and Google Sheets all
 * write the same few elements of, so the reader matches those elements
 * directly instead of building a DOM: it runs in the browser and in tests
 * alike. Formulas show their cached value; dates are formatted day-first. */

const ENTITIES: Record<string, string> = {
  amp: "&",
  lt: "<",
  gt: ">",
  quot: '"',
  apos: "'",
};

export function decodeXml(text: string): string {
  return text.replace(/&(#x[0-9a-f]+|#\d+|[a-z]+);/gi, (whole, ref: string) => {
    if (ref[0] === "#") {
      const code =
        ref[1] === "x" || ref[1] === "X"
          ? parseInt(ref.slice(2), 16)
          : parseInt(ref.slice(1), 10);
      return Number.isFinite(code) ? String.fromCodePoint(code) : whole;
    }
    return ENTITIES[ref] ?? whole;
  });
}

function attr(tag: string, name: string): string | undefined {
  const match = new RegExp(`\\s${name}="([^"]*)"`).exec(tag);
  return match ? decodeXml(match[1]) : undefined;
}

/** The text of every `<t>` inside a fragment, joined: a rich string is runs. */
function textOf(fragment: string): string {
  return decodeXml(
    [...fragment.matchAll(/<t(?:\s[^>]*)?>([^<]*)<\/t>/g)]
      .map((match) => match[1])
      .join("")
  );
}

/** xl/sharedStrings.xml: the strings cells refer to by index. */
export function parseSharedStrings(xml: string): string[] {
  return [...xml.matchAll(/<si>([\s\S]*?)<\/si>/g)].map((match) =>
    textOf(match[1])
  );
}

export type SheetRef = { name: string; part: string };

/** The sheets in workbook order, each with the part that holds its cells. */
export function parseWorkbook(
  workbookXml: string,
  relsXml: string
): SheetRef[] {
  const targets = new Map<string, string>();
  for (const [tag] of relsXml.matchAll(/<Relationship\s[^>]*>/g)) {
    const id = attr(tag, "Id");
    const target = attr(tag, "Target");
    if (id && target) {
      targets.set(
        id,
        target.startsWith("/") ? target.slice(1) : `xl/${target}`
      );
    }
  }
  const sheets: SheetRef[] = [];
  for (const [tag] of workbookXml.matchAll(/<sheet\s[^>]*>/g)) {
    const name = attr(tag, "name");
    const part = targets.get(attr(tag, "r:id") ?? "");
    if (name && part) sheets.push({ name, part });
  }
  return sheets;
}

/** Built-in number formats that are dates or times (ECMA-376 18.8.30). */
const BUILTIN_DATE_FORMATS = new Set([
  14, 15, 16, 17, 18, 19, 20, 21, 22, 45, 46, 47,
]);

function isDateFormatCode(code: string): boolean {
  // Quoted text and bracketed colours or conditions are not date tokens.
  const bare = code.replace(/"[^"]*"|\[[^\]]*\]|\\./g, "");
  return /[dmyhs]/i.test(bare) && !/^[#0.,%\s]*$/.test(bare);
}

/** xl/styles.xml: whether each cell style (by index) formats a date. */
export function parseDateStyles(xml: string): boolean[] {
  const custom = new Map<number, string>();
  for (const [tag] of xml.matchAll(/<numFmt\s[^>]*>/g)) {
    const id = Number(attr(tag, "numFmtId"));
    const code = attr(tag, "formatCode");
    if (Number.isFinite(id) && code !== undefined) custom.set(id, code);
  }
  const cellXfs = /<cellXfs[^>]*>([\s\S]*?)<\/cellXfs>/.exec(xml)?.[1] ?? "";
  return [...cellXfs.matchAll(/<xf\s[^>]*>/g)].map(([tag]) => {
    const id = Number(attr(tag, "numFmtId") ?? "0");
    const code = custom.get(id);
    return code !== undefined
      ? isDateFormatCode(code)
      : BUILTIN_DATE_FORMATS.has(id);
  });
}

/** An Excel serial day (1900 system) as DD.MM.YYYY, with the time if any. */
export function formatSerialDate(serial: number): string {
  // Serial 25569 is 1970-01-01; Excel's phantom 29 Feb 1900 sits before it.
  const ms = Math.round((serial - 25569) * 86_400_000);
  const date = new Date(ms);
  if (Number.isNaN(date.getTime())) return String(serial);
  const pad = (n: number) => String(n).padStart(2, "0");
  const day = `${pad(date.getUTCDate())}.${pad(date.getUTCMonth() + 1)}.${date.getUTCFullYear()}`;
  const seconds = ms % 86_400_000;
  return seconds === 0
    ? day
    : `${day} ${pad(date.getUTCHours())}:${pad(date.getUTCMinutes())}`;
}

/** "BC" → 54: a cell reference's column letters as a zero-based index. */
export function columnIndex(ref: string): number {
  let index = 0;
  for (const ch of ref.toUpperCase()) {
    if (ch < "A" || ch > "Z") break;
    index = index * 26 + (ch.charCodeAt(0) - 64);
  }
  return index - 1;
}

/** One worksheet part as rows of display strings; empty rows are dropped and
 * missing cells are empty strings, so columns line up. */
export function parseSheet(
  xml: string,
  shared: string[],
  dateStyles: boolean[]
): string[][] {
  const rows: string[][] = [];
  for (const [, body] of xml.matchAll(/<row\b[^>]*>([\s\S]*?)<\/row>/g)) {
    const row: string[] = [];
    for (const match of body.matchAll(
      /<c\b([^>]*?)(?:\/>|>([\s\S]*?)<\/c>)/g
    )) {
      const tag = ` ${match[1]}`;
      const inner = match[2] ?? "";
      const ref = attr(tag, "r");
      const column = ref ? columnIndex(ref) : row.length;
      const type = attr(tag, "t");
      const raw = /<v>([\s\S]*?)<\/v>/.exec(inner)?.[1];
      let value = "";
      if (type === "s") value = shared[Number(raw)] ?? "";
      else if (type === "inlineStr") value = textOf(inner);
      else if (type === "b")
        value = raw === "1" ? "TRUE" : raw === "0" ? "FALSE" : "";
      else if (raw !== undefined) {
        const text = decodeXml(raw);
        const number = Number(text);
        value =
          type !== "str" &&
          type !== "e" &&
          dateStyles[Number(attr(tag, "s") ?? "0")] &&
          Number.isFinite(number)
            ? formatSerialDate(number)
            : text;
      }
      while (row.length < column) row.push("");
      row[column] = value;
    }
    if (row.some((cell) => cell !== "")) rows.push(row);
  }
  return rows;
}
