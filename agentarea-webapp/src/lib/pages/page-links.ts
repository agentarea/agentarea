/** Where a link of a page leads. */
export type PageLink =
  /** A screen of the workspace, without its `/w/{slug}`. */
  | { kind: "inside"; path: string }
  | { kind: "outside"; url: string }
  /** Another screen of the page's own app, by its tool's name. */
  | { kind: "view"; view: string }
  /** What the page read from one of its connections. */
  | { kind: "source"; connector: string; tool: string | null };

// Screens that only show. One that acts on what its address says (a task's
// prompt, an approval, a sign-in) is not opened by a page.
const SHOWN = new Set([
  "agents",
  "apps",
  "connections",
  "dashboard",
  "events",
  "files",
  "inbox",
  "projects",
  "skills",
  "tasks",
  "triggers",
]);
const EVENT_QUERY = new Set(["event", "stream"]);

/** The link a page wrote as `href`, or null for one it cannot open. */
export function pageLink(href: string): PageLink | null {
  const source = /^source:([^/]+)(?:\/([^/]+))?$/.exec(href);
  if (source) {
    try {
      return {
        kind: "source",
        connector: decodeURIComponent(source[1]),
        tool: source[2] ? decodeURIComponent(source[2]) : null,
      };
    } catch {
      return null;
    }
  }
  if (/^\/(?![/\\])/.test(href)) {
    // Parsed first: `..`, `%2e%2e` and `\` are resolved as the browser would.
    const url = new URL(href, "https://inside.invalid");
    if (url.origin !== "https://inside.invalid" || url.hash) return null;
    const [, screen] = url.pathname.split("/");
    if (!SHOWN.has(screen)) return null;
    const asked = [...url.searchParams.keys()];
    if (
      asked.length > 0 &&
      (screen !== "events" || asked.some((name) => !EVENT_QUERY.has(name)))
    ) {
      return null;
    }
    return { kind: "inside", path: url.pathname + url.search };
  }
  const view = /^([a-z0-9][a-z0-9_-]*)\.html$/.exec(href);
  if (view) {
    return { kind: "view", view: view[1] === "index" ? "open" : view[1] };
  }
  const url = outsideUrl(href);
  return url === null ? null : { kind: "outside", url };
}

/** `text` as a web address, or null when it is not one, whole. */
export function outsideUrl(text: string): string | null {
  if (!/^https?:\/\//i.test(text) || !URL.canParse(text)) return null;
  const url = new URL(text);
  return url.username || url.password ? null : url.href;
}

/**
 * Adds to `known` every web address that is a value of its own in `data`. A
 * page may open only those: one it put together itself could carry what it
 * read to somebody else's site.
 */
export function collectUrls(data: unknown, known: Set<string>): void {
  const left = [data];
  while (left.length > 0) {
    const value = left.pop();
    if (typeof value === "string") {
      const url = outsideUrl(value);
      if (url !== null) known.add(url);
    } else if (value !== null && typeof value === "object") {
      for (const each of Object.values(value)) left.push(each);
    }
  }
}
