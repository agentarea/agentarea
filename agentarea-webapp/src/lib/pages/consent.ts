/**
 * Which pages this person let read data as them, remembered in their browser
 * by content: a page somebody changed asks again.
 */
export type ConsentTo = {
  userId: string;
  workspace: string;
  /** What was allowed: the SHA-256 of a page's content, or a version of an app. */
  sha: string;
  /** What it reads: a name may come to mean another connection, and a tool
   * that was closed to them may open. */
  connections: { id: string; tools: string[] }[];
};

const storageKey = ({ userId, workspace, sha }: ConsentTo) =>
  `agentarea:page-reads:${userId}:${workspace}:${sha}`;

const allowed = ({ connections }: ConsentTo) =>
  JSON.stringify(
    connections.map(({ id, tools }) => [id, ...[...tools].sort()]).sort()
  );

export function hasConsented(to: ConsentTo): boolean {
  try {
    return localStorage.getItem(storageKey(to)) === allowed(to);
  } catch {
    // Storage is off in this browser: ask each time.
    return false;
  }
}

export function rememberConsent(to: ConsentTo): void {
  try {
    localStorage.setItem(storageKey(to), allowed(to));
  } catch {
    // As above.
  }
}
