import "server-only";
import { AsyncLocalStorage } from "node:async_hooks";

const named = new AsyncLocalStorage<string>();

/**
 * Runs `fn` acting in workspace `slug` whatever page the action was posted
 * from: for a page that lists several workspaces' items and acts on each in
 * its own. The API still checks the caller's membership.
 */
export function inWorkspace<T>(slug: string, fn: () => Promise<T>): Promise<T> {
  return named.run(slug, fn);
}

/** The workspace inWorkspace named for this call, if any. */
export function namedWorkspace(): string | undefined {
  return named.getStore();
}
