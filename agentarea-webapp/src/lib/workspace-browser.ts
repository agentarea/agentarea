import {
  allWorkspacesTarget,
  workspaceSlugFromPath,
} from "@/lib/workspace-routes";
import { WORKSPACE_REFERENCE_HEADER } from "@/lib/workspaces";

/**
 * The workspace of the `/w/{slug}` page the browser is on, or the one an
 * all-workspaces page has an item of open, for code outside React;
 * components use `useWorkspaceSlug()`.
 */
export function currentWorkspaceSlug(): string | null {
  if (typeof window === "undefined") return null;
  const { pathname, search } = window.location;
  return (
    workspaceSlugFromPath(pathname) ?? allWorkspacesTarget(pathname, search)
  );
}

/** The header a browser call to an /api route handler carries. */
export function currentWorkspaceHeaders(): Record<string, string> {
  const slug = currentWorkspaceSlug();
  return slug ? { [WORKSPACE_REFERENCE_HEADER]: slug } : {};
}
