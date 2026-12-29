import type { PageAnswer } from "./live-page";

/** One read a page made, as its sources show it. */
export type PageReadRecord = {
  id: number;
  /** The connection's name in the page's declaration. */
  connector: string;
  tool: string;
  args: Record<string, unknown>;
  startedAt: number;
  /** Null while it is being read. */
  done: { at: number; answer: PageAnswer } | null;
};

type Kept = { at: number; reading: Promise<TimedAnswer> };
export type TimedAnswer = { startedAt: number; at: number; answer: PageAnswer };

/**
 * What pages were answered a moment ago, so the next screen of an app does not
 * wait for what the one before it has just read. It lives as long as the tab,
 * and only an answer that worked is kept.
 */
export function answerCache(ttlMs: number, max: number, now = Date.now) {
  const kept = new Map<string, Kept>();
  return function read(
    key: string,
    ask: () => Promise<PageAnswer>,
    /** Read it again whatever is kept. */
    fresh: boolean
  ): Promise<TimedAnswer> {
    const found = kept.get(key);
    if (found && !fresh && now() - found.at < ttlMs) return found.reading;
    const startedAt = now();
    const reading = ask().then(
      (answer) => {
        const at = now();
        if (kept.get(key) === mine) {
          if (answer.ok) mine.at = at;
          else kept.delete(key);
        }
        return { startedAt, at, answer };
      },
      (error: unknown) => {
        if (kept.get(key) === mine) kept.delete(key);
        throw error;
      }
    );
    const mine: Kept = { at: startedAt, reading };
    kept.delete(key);
    kept.set(key, mine);
    const [oldest] = kept.keys();
    if (kept.size > max) kept.delete(oldest);
    return reading;
  };
}

/** The records in an answer: itself, or its longest list of objects. */
export function recordsOf(data: unknown): Record<string, unknown>[] | null {
  const isRecord = (value: unknown): value is Record<string, unknown> =>
    value !== null && typeof value === "object" && !Array.isArray(value);
  const lists = (
    Array.isArray(data) ? [data] : isRecord(data) ? Object.values(data) : []
  ).filter(
    (value): value is Record<string, unknown>[] =>
      Array.isArray(value) && value.length > 0 && value.every(isRecord)
  );
  return lists.sort((a, b) => b.length - a.length)[0] ?? null;
}

/** What a page got from one of its connections, in a line. */
export type SourceState =
  | { kind: "none" | "reading" | "failed" }
  | { kind: "read"; at: number; records: number };

/** Where the reads of one connection stand; the oldest answer dates them all. */
export function sourceState(reads: PageReadRecord[]): SourceState {
  if (reads.length === 0) return { kind: "none" };
  const answered = reads.flatMap(({ done }) => done ?? []);
  if (answered.length < reads.length) return { kind: "reading" };
  if (answered.some(({ answer }) => !answer.ok)) return { kind: "failed" };
  return {
    kind: "read",
    at: Math.min(...answered.map(({ at }) => at)),
    records: answered.reduce(
      (sum, { answer }) =>
        sum + (answer.ok ? (recordsOf(answer.data)?.length ?? 0) : 0),
      0
    ),
  };
}
