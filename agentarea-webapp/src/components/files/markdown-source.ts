/** A markdown file split into its YAML front matter and the body an editor shows. */
export type MarkdownSource = { frontmatter: string; body: string };

const FRONTMATTER = /^---\r?\n[\s\S]*?\r?\n---[ \t]*(?:\r?\n|$)/;

/**
 * Front matter is the file's metadata, not prose: an editor that does not know
 * it reads it as a rule and a heading, and one keystroke there breaks it.
 */
export function splitFrontmatter(text: string): MarkdownSource {
  const match = FRONTMATTER.exec(text);
  if (!match) return { frontmatter: "", body: text };
  return { frontmatter: match[0], body: text.slice(match[0].length) };
}

export function joinFrontmatter({ frontmatter, body }: MarkdownSource): string {
  if (!frontmatter) return body;
  const head = frontmatter.endsWith("\n") ? frontmatter : `${frontmatter}\n`;
  return head + body;
}

const WIKILINK = /\\\[\\\[([^\]\n]+?)\]\]/g;
const INTRAWORD_UNDERSCORE = /(?<=[\p{L}\p{N}])\\_(?=[\p{L}\p{N}])/gu;

/**
 * Undoes two escapes a markdown serializer adds to plain text although they
 * change nothing it renders: `[[note]]` links, which agents and Obsidian read
 * literally, and an underscore inside a word such as `report_final.md`, which
 * GFM never takes for emphasis.
 */
export function relaxEscapes(escaped: string): string {
  return escaped.replace(WIKILINK, "[[$1]]").replace(INTRAWORD_UNDERSCORE, "_");
}
