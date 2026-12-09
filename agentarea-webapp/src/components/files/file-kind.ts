/** What an office package is, for the viewer. It goes by the bytes (see
 * content-sniff.ts) and, for a ZIP, the entries inside it, never the name. */

/** A ZIP's local file header, or the end record of an empty archive. */
export function isZip(head: Uint8Array): boolean {
  return (
    head.length >= 4 &&
    head[0] === 0x50 &&
    head[1] === 0x4b &&
    ((head[2] === 0x03 && head[3] === 0x04) ||
      (head[2] === 0x05 && head[3] === 0x06))
  );
}

export type PackageKind = "docx" | "xlsx" | "pptx" | "archive";

/** Which Office Open XML package a ZIP is, by the part every one must have.
 * Anything else is an archive to list. */
export function packageKind(entries: Iterable<string>): PackageKind {
  const names = new Set(entries);
  if (names.has("word/document.xml")) return "docx";
  if (names.has("xl/workbook.xml")) return "xlsx";
  if (names.has("ppt/presentation.xml")) return "pptx";
  return "archive";
}

/** The slide parts of a .pptx in slide order: slide10 after slide9. */
export function slideParts(entries: Iterable<string>): string[] {
  const numbered: [number, string][] = [];
  for (const name of entries) {
    const match = /^ppt\/slides\/slide(\d+)\.xml$/.exec(name);
    if (match) numbered.push([Number(match[1]), name]);
  }
  return numbered.sort((a, b) => a[0] - b[0]).map(([, name]) => name);
}

const ENTITIES: Record<string, string> = {
  amp: "&",
  lt: "<",
  gt: ">",
  quot: '"',
  apos: "'",
};

function decodeXml(text: string): string {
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

/** The paragraphs of one slide's text, in document order; empty ones dropped. */
export function slideText(xml: string): string[] {
  const paragraphs: string[] = [];
  for (const paragraph of xml.split(/<\/a:p>/)) {
    const runs = [...paragraph.matchAll(/<a:t(?:\s[^>]*)?>([^<]*)<\/a:t>/g)];
    const text = decodeXml(runs.map((run) => run[1]).join("")).trim();
    if (text) paragraphs.push(text);
  }
  return paragraphs;
}
