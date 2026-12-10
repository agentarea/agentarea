"use client";

import {
  createContext,
  createElement,
  useContext,
  useMemo,
  type ReactNode,
} from "react";
import { useParams, usePathname, useRouter } from "next/navigation";
import {
  prefixWorkspaceHref,
  stripWorkspacePrefix,
  workspacePath,
  workspaceSlugFromPath,
} from "@/lib/workspace-routes";

const WorkspaceScopeContext = createContext<string | null>(null);

/**
 * Renders children as if on a page of workspace `slug`: their links, router
 * calls and API calls land there. For a page listing several workspaces' items
 * (the all-workspaces inbox), around each item and its open pane.
 */
export function WorkspaceScope({
  slug,
  children,
}: {
  slug: string;
  children: ReactNode;
}) {
  return createElement(
    WorkspaceScopeContext.Provider,
    { value: slug },
    children
  );
}

/**
 * The slug of the workspace this renders in: a WorkspaceScope around it, else
 * the `/w/{slug}` page it is on, else null. Read from the route params, and
 * from the path when there are none: a `/w/{slug}/...` URL that matches no
 * page renders the not-found page with the workspace sidebar but without
 * params, and its links must still stay in the workspace.
 */
export function useWorkspaceSlug(): string | null {
  const scoped = useContext(WorkspaceScopeContext);
  const params = useParams<{ workspace?: string }>();
  const pathname = usePathname();
  return scoped ?? params?.workspace ?? workspaceSlugFromPath(pathname ?? "");
}

/** Build a link to `path` inside the current workspace. */
export function useWorkspacePath(): (path: string) => string {
  const slug = useWorkspaceSlug();
  return useMemo(
    () => (path: string) => (slug ? workspacePath(slug, path) : path),
    [slug]
  );
}

/** The router, with in-app paths (`/agents/1`) kept in the current workspace. */
export function useWorkspaceRouter() {
  const router = useRouter();
  const slug = useWorkspaceSlug();
  return useMemo(
    () => ({
      ...router,
      push: (href: string, options?: Parameters<typeof router.push>[1]) =>
        router.push(prefixWorkspaceHref(href, slug), options),
      replace: (href: string, options?: Parameters<typeof router.replace>[1]) =>
        router.replace(prefixWorkspaceHref(href, slug), options),
      prefetch: (
        href: string,
        options?: Parameters<typeof router.prefetch>[1]
      ) => router.prefetch(prefixWorkspaceHref(href, slug), options),
    }),
    [router, slug]
  );
}

/** The pathname without its `/w/{slug}` prefix, as app code writes paths. */
export function useWorkspacePathname(): string {
  return stripWorkspacePrefix(usePathname());
}
