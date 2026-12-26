/**
 * The workspace a page belongs to lives in its URL: `/w/{slug}/agents/...`.
 * App code keeps writing unprefixed paths (`/agents/123`); the link, router
 * and redirect helpers add the prefix from the slug of the page they run on.
 */

export const WORKSPACE_PATH_PREFIX = "/w";

// Top-level segments under the route groups of src/app/w/[workspace]. Kept in
// step with the directories by workspace-routes.test.ts.
export const WORKSPACE_ROUTES = [
  "admin",
  "agents",
  "apps",
  "approve",
  "budgets",
  "bundles",
  "channels",
  "clients",
  "connect",
  "connections",
  "dashboard",
  "events",
  "explore",
  "files",
  "inbox",
  "infrastructure",
  "members",
  "models",
  "network",
  "pages",
  "policies",
  "projects",
  "secrets",
  "settings",
  "skills",
  "tasks",
  "team",
  "triggers",
  "workplace",
] as const;

export const WORKSPACE_HOME = "/dashboard";

/**
 * The pages that read every workspace of the caller at once. They sit outside
 * any `/w/{slug}`: no single workspace scopes them.
 */
export const ALL_WORKSPACES_PATH = "/all";

export function isAllWorkspacesPath(pathname: string): boolean {
  const [path] = splitSuffix(pathname);
  return (
    path === ALL_WORKSPACES_PATH || path.startsWith(`${ALL_WORKSPACES_PATH}/`)
  );
}

/**
 * The workspace an all-workspaces page acts in: the one whose item it has
 * open, named by `?workspace=`. What that item's pane sends — server actions,
 * which post to the page URL, and calls to /api routes — goes there; with
 * nothing open the page acts in none.
 */
export function allWorkspacesTarget(
  pathname: string,
  search: string
): string | null {
  if (!isAllWorkspacesPath(pathname)) return null;
  return new URLSearchParams(search).get(ALL_WORKSPACES_TARGET_PARAM) || null;
}

export const ALL_WORKSPACES_TARGET_PARAM = "workspace";

const ROUTE_SET: ReadonlySet<string> = new Set(WORKSPACE_ROUTES);

/**
 * Where `/` lands inside the personal workspace. An MCP OAuth callback that
 * could not resolve its connection redirects to `/?oauth=error&reason=...`;
 * that lands on the connections list with the result kept, so the failure is
 * shown instead of dropped on the way to the dashboard.
 */
export function rootLandingPath(query: URLSearchParams): string {
  if (query.get("oauth") !== "error") return WORKSPACE_HOME;
  const kept = new URLSearchParams({ oauth: "error" });
  const reason = query.get("reason");
  if (reason) kept.set("reason", reason);
  return `/connections?${kept}`;
}

function splitSuffix(path: string): [string, string] {
  const index = path.search(/[?#]/);
  return index === -1 ? [path, ""] : [path.slice(0, index), path.slice(index)];
}

/**
 * True on a page of one agent (`/agents/{ref}/...`, unprefixed): those pages
 * swap the main sidebar for the agent's own. The list and the create wizard
 * are not one agent's.
 */
export function isAgentPagePath(path: string): boolean {
  const [pathname] = splitSuffix(path);
  const [, section, ref] = pathname.split("/");
  return section === "agents" && Boolean(ref) && ref !== "create";
}

/** True for an unprefixed in-app path such as `/agents/1?tab=x`. */
export function isWorkspaceRoute(path: string): boolean {
  if (!path.startsWith("/") || path.startsWith("//")) return false;
  const [pathname] = splitSuffix(path);
  const first = pathname.split("/")[1] ?? "";
  return ROUTE_SET.has(first);
}

/** `workspacePath("acme", "/agents/1")` → `/w/acme/agents/1`. */
export function workspacePath(slug: string, path: string): string {
  const base = `${WORKSPACE_PATH_PREFIX}/${encodeURIComponent(slug)}`;
  if (path === "/" || path === "") return base;
  return path.startsWith("/") ? `${base}${path}` : `${base}/${path}`;
}

/** Prefix `href` when it is a workspace route and a slug is known. */
export function prefixWorkspaceHref(href: string, slug: string | null): string {
  return slug && isWorkspaceRoute(href) ? workspacePath(slug, href) : href;
}

/** The slug of a `/w/{slug}/...` pathname, or null for any other path. */
export function workspaceSlugFromPath(pathname: string): string | null {
  const [path] = splitSuffix(pathname);
  const segments = path.split("/");
  if (segments[0] !== "" || `/${segments[1]}` !== WORKSPACE_PATH_PREFIX) {
    return null;
  }
  const raw = segments[2];
  if (!raw) return null;
  try {
    return decodeURIComponent(raw);
  } catch {
    return null;
  }
}

/** `/w/acme/agents/1` → `/agents/1`; `/w/acme` → `/`; other paths unchanged. */
export function stripWorkspacePrefix(pathname: string): string {
  if (workspaceSlugFromPath(pathname) === null) return pathname;
  const rest = pathname.split("/").slice(3).join("/");
  return `/${rest}`;
}

/**
 * Where switching workspace lands: the same top-level section, without the
 * ids below it, which belong to the workspace being left.
 */
export function workspaceSection(pathname: string): string {
  const first = stripWorkspacePrefix(pathname).split(/[/?#]/)[1] ?? "";
  return ROUTE_SET.has(first) ? `/${first}` : WORKSPACE_HOME;
}
