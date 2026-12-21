// Folds runs of the same task that stopped again into one row, so a task
// failing on repeat reads as one problem with a count.

type StoppedRun = {
  task_id: string;
  agent_id: string;
  error: string | null;
  occurred_at: string;
  description?: string;
};

export type StoppedKind = "blocked" | "failed";

export type StoppedGroup<T> = {
  key: string;
  kind: StoppedKind;
  /** The most recent run of the group; the row links to it. */
  latest: T;
  count: number;
  /** The task's description, as the task lists title it. */
  title: string | null;
  /** First line of the most recent run's error. */
  reason: string | null;
};

/** A copy of `items`, the most recent first; items with no time go last. */
export function newestFirst<T>(
  items: T[],
  at: (item: T) => string | null | undefined
): T[] {
  const time = (item: T) => {
    const iso = at(item);
    return iso ? Date.parse(iso) : -Infinity;
  };
  return [...items].sort((a, b) => time(b) - time(a));
}

export function firstLine(text: string | null | undefined): string | null {
  return text?.split("\n")[0] || null;
}

/**
 * One group per kind, agent and task description (the error when there is
 * none), the most recent first.
 */
export function groupStopped<B extends StoppedRun, F extends StoppedRun>(
  blocked: B[],
  failed: F[]
): StoppedGroup<B | F>[] {
  const groups = new Map<string, StoppedGroup<B | F>>();
  const add = (kind: StoppedKind, run: B | F) => {
    const title = run.description || null;
    const reason = firstLine(run.error);
    const key = [
      kind,
      run.agent_id,
      title ?? "",
      title ? "" : (reason ?? ""),
    ].join("\u0000");
    const group = groups.get(key);
    if (!group) {
      groups.set(key, { key, kind, latest: run, count: 1, title, reason });
      return;
    }
    group.count += 1;
    if (Date.parse(run.occurred_at) > Date.parse(group.latest.occurred_at)) {
      group.latest = run;
      group.reason = reason;
    }
  };
  blocked.forEach((run) => add("blocked", run));
  failed.forEach((run) => add("failed", run));
  return [...groups.values()].sort(
    (a, b) =>
      Date.parse(b.latest.occurred_at) - Date.parse(a.latest.occurred_at)
  );
}
