/**
 * An event's body laid out to be read rather than parsed: whatever the source,
 * its plain fields become values, its URLs links and its long or HTML strings
 * text. Nested objects stay in the raw JSON beside it.
 */
export type ReadableField =
  | { key: string; kind: "value"; text: string }
  | { key: string; kind: "link"; url: string }
  | { key: string; kind: "text"; text: string };

/** Past this a string reads as a text, not a value. */
const LONG = 160;

const ENTITIES: Record<string, string> = {
  amp: "&",
  lt: "<",
  gt: ">",
  quot: '"',
  apos: "'",
  nbsp: " ",
  hellip: "…",
  mdash: "—",
  ndash: "–",
  laquo: "«",
  raquo: "»",
};

function decodeEntities(text: string): string {
  return text.replace(
    /&(#x[0-9a-f]+|#\d+|[a-z]+);/gi,
    (match, code: string) => {
      if (code[0] === "#") {
        const n =
          code[1] === "x" || code[1] === "X"
            ? parseInt(code.slice(2), 16)
            : parseInt(code.slice(1), 10);
        return Number.isFinite(n) ? String.fromCodePoint(n) : match;
      }
      return ENTITIES[code.toLowerCase()] ?? match;
    }
  );
}

/** Tags whose end is a paragraph break. */
const BLOCKS = new Set([
  "p",
  "div",
  "li",
  "h1",
  "h2",
  "h3",
  "h4",
  "h5",
  "h6",
  "blockquote",
  "figure",
]);

/** Tags whose contents are not words. */
const SKIPPED = new Set(["script", "style"]);

/** The words of an HTML fragment, its paragraphs as blank lines. Shown as text, never as markup. */
export function htmlToText(html: string): string {
  let words = "";
  let skipping: string | null = null;
  let at = 0;
  while (at < html.length) {
    const open = html.indexOf("<", at);
    const textEnd = open === -1 ? html.length : open;
    if (!skipping) words += html.slice(at, textEnd);
    if (open === -1) break;
    const close = html.indexOf(">", open);
    // An unclosed tag ends the fragment.
    if (close === -1) break;
    const tag = html
      .slice(open + 1, close)
      .trim()
      .toLowerCase();
    const ending = tag.startsWith("/");
    const name = /^\/?\s*([a-z][a-z0-9]*)/.exec(tag)?.[1] ?? "";
    if (skipping) {
      if (ending && name === skipping) skipping = null;
    } else if (!ending && SKIPPED.has(name)) {
      skipping = name;
    } else if (name === "br") {
      words += "\n";
    } else if (ending && BLOCKS.has(name)) {
      words += "\n\n";
    }
    at = close + 1;
  }
  return decodeEntities(words)
    .replace(/[ \t ]+/g, " ")
    .replace(/ *\n */g, "\n")
    .replace(/\n{3,}/g, "\n\n")
    .trim();
}

const isUrl = (text: string) => /^https?:\/\/\S+$/i.test(text);
const looksLikeHtml = (text: string) => /<\/?[a-z][^>]*>/i.test(text);
const isScalar = (v: unknown): v is string | number | boolean =>
  typeof v === "string" || typeof v === "number" || typeof v === "boolean";

/**
 * The body's fields in reading order: values, then links, then texts. The
 * one the header already shows (`summary`) and empty or nested ones are left
 * out; null when nothing is left to lay out.
 */
export function readableBody(
  body: unknown,
  summary: string | null
): ReadableField[] | null {
  if (typeof body !== "object" || body === null || Array.isArray(body)) {
    return null;
  }
  const values: ReadableField[] = [];
  const links: ReadableField[] = [];
  const texts: ReadableField[] = [];
  for (const [key, raw] of Object.entries(body as Record<string, unknown>)) {
    if (Array.isArray(raw)) {
      if (raw.length > 0 && raw.every(isScalar)) {
        values.push({ key, kind: "value", text: raw.join(", ") });
      }
      continue;
    }
    if (!isScalar(raw)) continue;
    const text = String(raw).trim();
    if (text === "" || text === summary) continue;
    if (typeof raw === "string" && isUrl(text)) {
      links.push({ key, kind: "link", url: text });
    } else if (typeof raw === "string" && looksLikeHtml(text)) {
      const plain = htmlToText(text);
      if (plain) texts.push({ key, kind: "text", text: plain });
    } else if (text.length > LONG || text.includes("\n")) {
      texts.push({ key, kind: "text", text });
    } else {
      values.push({ key, kind: "value", text });
    }
  }
  const fields = [...values, ...links, ...texts];
  return fields.length > 0 ? fields : null;
}
