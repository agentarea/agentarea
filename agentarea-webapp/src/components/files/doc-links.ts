/** Links between the documents of one folder.
 *
 * A wiki page links its neighbours relative to itself (`../people/denis.md`).
 * The viewer opens files by their path from the folder's root, so each such
 * link is rewritten to that path before the page is rendered. A link that
 * climbs above the root leads nowhere here and is kept as its text. */

const EXTERNAL = /^([a-z][a-z0-9+.-]*:|\/|#)/i;

/** `target` resolved against the folder `dir`, or null above the root. */
export function resolveFromFolder(dir: string, target: string): string | null {
  const parts = dir ? dir.split("/").filter(Boolean) : [];
  for (const segment of target.split("/")) {
    if (segment === "" || segment === ".") continue;
    if (segment === "..") {
      if (!parts.length) return null;
      parts.pop();
    } else {
      parts.push(segment);
    }
  }
  return parts.join("/");
}

export function resolveDocumentLinks(
  markdown: string,
  filePath: string
): string {
  const dir = filePath.split("/").slice(0, -1).join("/");
  return markdown.replace(
    /\[([^\]]+)\]\(([^)\s]+)\)/g,
    (whole, text: string, target: string) => {
      if (EXTERNAL.test(target)) return whole;
      const cut = target.search(/[?#]/);
      const path = cut < 0 ? target : target.slice(0, cut);
      const suffix = cut < 0 ? "" : target.slice(cut);
      if (!path) return whole;
      const resolved = resolveFromFolder(dir, path);
      return resolved ? `[${text}](${resolved}${suffix})` : text;
    }
  );
}
