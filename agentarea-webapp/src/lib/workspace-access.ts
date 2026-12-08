import type { WorkspaceResponse } from "@/api/client/types.gen";

export type WorkspaceAccess = NonNullable<WorkspaceResponse["access"]>;

/** Where a person with selected-folder access lands and may go. */
export const SELECTED_ACCESS_HOME = "/projects";

const FOLDER_ROUTES_CLOSED_TO_SELECTED = new Set(["/projects/create"]);

function isFolderRoute(path: string): boolean {
  if (FOLDER_ROUTES_CLOSED_TO_SELECTED.has(path)) return false;
  return (
    path === SELECTED_ACCESS_HOME || path.startsWith(`${SELECTED_ACCESS_HOME}/`)
  );
}

/**
 * Where a workspace page sends the caller instead of rendering: null when the
 * path is theirs to open. `path` is unprefixed (`/projects/1`, no `/w/{slug}`)
 * and may carry a query or hash. Whole-workspace access opens everything.
 */
export function workspaceAccessRedirect(
  access: WorkspaceAccess | undefined,
  path: string
): string | null {
  if (access !== "selected") return null;
  const pathname = path.split(/[?#]/)[0].replace(/(.)\/+$/, "$1");
  return isFolderRoute(pathname) ? null : SELECTED_ACCESS_HOME;
}

/** The navigation a caller sees: folders only for selected access. */
export function navSectionsForAccess<S extends { items: { url: string }[] }>(
  access: WorkspaceAccess | undefined,
  sections: S[]
): S[] {
  if (access !== "selected") return sections;
  return sections
    .map((section) => ({
      ...section,
      items: section.items.filter((item) => item.url === SELECTED_ACCESS_HOME),
    }))
    .filter((section) => section.items.length > 0);
}
