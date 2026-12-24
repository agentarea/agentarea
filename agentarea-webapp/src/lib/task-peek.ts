/** The query param that opens a task beside whatever page is on screen. */
export const TASK_PEEK_PARAM = "task";

/** The task a link leads to, or null for a tab of a task and any other page. */
export function taskIdFromHref(href: string): string | null {
  return (
    /^\/tasks\/([0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12})$/i.exec(
      href
    )?.[1] ?? null
  );
}

/** A click the browser would follow in the same tab, not a new tab or window. */
export function isPlainClick(event: {
  button: number;
  metaKey: boolean;
  ctrlKey: boolean;
  shiftKey: boolean;
  altKey: boolean;
}): boolean {
  return (
    event.button === 0 &&
    !event.metaKey &&
    !event.ctrlKey &&
    !event.shiftKey &&
    !event.altKey
  );
}

/** The id `step` rows from `current`; null at either end or off the list. */
export function neighbourId(
  ids: string[],
  current: string,
  step: 1 | -1
): string | null {
  const index = ids.indexOf(current);
  return index === -1 ? null : (ids[index + step] ?? null);
}
