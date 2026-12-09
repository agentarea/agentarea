/** The documents a folder's overview leads with.
 *
 * A folder has no pinned pages, so the overview takes the markdown near its
 * root: a README or overview first, then the other pages one level down.
 * Instructions written for agents are not reading for people. */

const FOR_AGENTS = new Set(["agents.md", "claude.md"]);
const LEADING = ["readme", "overview", "index"];

function rank(path: string): number {
  const name = (path.split("/").pop() ?? "").toLowerCase().replace(/\.md$/, "");
  const lead = LEADING.indexOf(name);
  const depth = path.split("/").length - 1;
  return depth * 10 + (lead < 0 ? LEADING.length : lead);
}

export function keyDocuments(paths: string[], limit = 4): string[] {
  return paths
    .filter((path) => {
      const name = path.split("/").pop()?.toLowerCase() ?? "";
      return (
        name.endsWith(".md") &&
        !FOR_AGENTS.has(name) &&
        path.split("/").length <= 2
      );
    })
    .sort((a, b) => rank(a) - rank(b) || a.localeCompare(b))
    .slice(0, limit);
}

/** The first `# ` heading of a markdown page. */
export function markdownTitle(markdown: string): string | null {
  const match = /^#\s+(.+?)\s*#*\s*$/m.exec(markdown);
  return match ? match[1] : null;
}
