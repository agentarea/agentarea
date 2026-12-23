/** One thing open beside a task's conversation, each in a tab of its own. */
export type SideTab =
  | { kind: "browser"; connectionId: string }
  | { kind: "file"; path: string };

/** A tab's name in the strip and in the address bar. */
export const browserTab = (connectionId: string) => `browser:${connectionId}`;
export const fileTab = (path: string) => `file:${path}`;

export function readSideTab(id: string): SideTab | null {
  const [, kind, rest] = /^(browser|file):([\s\S]+)$/.exec(id) ?? [];
  if (kind === "browser") return { kind, connectionId: rest };
  if (kind === "file") return { kind, path: rest };
  return null;
}
