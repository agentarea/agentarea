import type {
  FeedEventResponse,
  Processing,
  ProcessingStatus,
} from "@/api/client/types.gen";
import type { DateFormatter } from "@/lib/dates";
import { getTaskStatusPresentation, type StatusKind } from "@/lib/status";

/** What the platform did with an event, as the feed filters it. */
export const PROCESSING_RESULTS: readonly ProcessingStatus[] = [
  "queued",
  "processing",
  "handled",
  "error",
  "no_handlers",
  "skipped",
];

/** The workspace feed's view, all of it in the URL. */
export interface FeedState {
  stream?: string;
  /** One source type: the API filters by one. */
  source_type?: string;
  /** One source of a stream, by its id. */
  source?: string;
  kind?: string;
  result?: ProcessingStatus;
  session?: string;
  sender?: string;
  /** The event open in the side panel. */
  event?: string;
  /** An older page: the sequence it starts before. */
  before?: string;
}

/** The source type of the events the platform writes about its own tasks. */
export const PLATFORM_SOURCE_TYPE = "platform";

const KEYS = [
  "stream",
  "source_type",
  "source",
  "kind",
  "result",
  "session",
  "sender",
  "event",
  "before",
] as const;

const UUID =
  /^[0-9a-f]{8}-?[0-9a-f]{4}-?[0-9a-f]{4}-?[0-9a-f]{4}-?[0-9a-f]{12}$/i;

export function parseFeedState(
  params: Record<string, string | string[] | undefined>
): FeedState {
  const state: FeedState = {};

  for (const key of KEYS) {
    const value = params[key];
    if (typeof value !== "string" || value === "") continue;
    if (key === "result") {
      const result = PROCESSING_RESULTS.find((r) => r === value);
      if (result) state.result = result;
    } else if (key === "event" || key === "source") {
      // An event or a source is named by its id; anything else (an old
      // link's sequence) opens nothing rather than failing the read.
      if (UUID.test(value)) state[key] = value;
    } else {
      state[key] = value;
    }
  }
  return state;
}

/** A feed URL; `patch` replaces values, an `undefined` in it removes one. */
export function feedHref(state: FeedState, patch: Partial<FeedState> = {}) {
  const merged: FeedState = { ...state, ...patch };
  const params = new URLSearchParams();
  for (const key of KEYS) {
    const value = merged[key];
    if (value) params.set(key, value);
  }
  const query = params.toString();
  return `/events${query ? `?${query}` : ""}`;
}

/** The feed narrowed to one stream, with `event` open in it. */
export function streamFeedHref(streamId: string, event?: string): string {
  return feedHref({ stream: streamId, event });
}

/** An event by its id, opened in the feed of whichever stream holds it. */
export function eventByIdHref(eventId: string): string {
  return `/events/event/${encodeURIComponent(eventId)}`;
}

const LEGACY_OUTCOMES: Record<string, ProcessingStatus | undefined> = {
  all: undefined,
  reacted: "handled",
  skipped: "skipped",
  error: "error",
  unheard: "no_handlers",
};

/**
 * What a stream page URL from before the shared feed asked for: its
 * `?outcome=` as a result, and its `?event=` as a sequence. Null when the URL
 * carries neither.
 */
export function legacyStreamQuery(
  params: Record<string, string | string[] | undefined>
): { result?: ProcessingStatus; sequence?: number } | null {
  const outcome = typeof params.outcome === "string" ? params.outcome : null;
  const event = typeof params.event === "string" ? params.event : "";
  const sequence = /^\d+$/.test(event) ? Number(event) : undefined;
  if (outcome === null && sequence === undefined) return null;
  const result = outcome === null ? undefined : LEGACY_OUTCOMES[outcome];
  return {
    ...(result ? { result } : {}),
    ...(sequence !== undefined ? { sequence } : {}),
  };
}

/** The feed's filters as the API names them. */
export function feedApiQuery(state: FeedState) {
  return {
    stream_id: state.stream,
    source_type: state.source_type,
    source_id: state.source,
    kind: state.kind,
    result: state.result,
    session_key: state.session,
    sender: state.sender,
  };
}

/**
 * The live tail's query: the feed's filters but the result, which changes as
 * an event is handled and is applied here instead (`matchesResult`).
 */
export function liveQuery(state: FeedState): string {
  const { result: _result, ...rest } = feedApiQuery(state);
  return Object.entries(rest)
    .filter((entry): entry is [string, string] => Boolean(entry[1]))
    .map(
      ([key, value]) =>
        `${key}=${encodeURIComponent(value).replace(/%2A/g, "*")}`
    )
    .join("&");
}

export function matchesResult(
  event: FeedEventResponse,
  result: ProcessingStatus | undefined
): boolean {
  return result === undefined || event.processing.status === result;
}

/** A result a row shows as its glyph alone: nothing in it asks to be read. */
export function rowStatusQuiet(status: ProcessingStatus): boolean {
  return (
    status === "no_handlers" || status === "skipped" || status === "handled"
  );
}

/** What became of an event, as its row says it. */
export type EventFate =
  | { key: "queued" | "processing" | "nobody" | "skipped" | "passedOn" }
  | { key: "failed"; count: number }
  | { key: "tasks"; count: number; status: StatusKind };

const TASK_URGENCY: StatusKind[] = ["failed", "attention", "running", "queued"];

export function eventFate(p: Processing): EventFate {
  switch (p.status) {
    case "queued":
    case "processing":
      return { key: p.status };
    case "no_handlers":
      return { key: "nobody" };
    case "skipped":
      return { key: "skipped" };
    case "error":
      return { key: "failed", count: p.errors };
  }
  const tasks = p.tasks ?? [];
  if (tasks.length === 0) return { key: "passedOn" };
  const kinds = tasks.map((t) => getTaskStatusPresentation(t.status).kind);
  const status = TASK_URGENCY.find((k) => kinds.includes(k)) ?? "done";
  return { key: "tasks", count: tasks.length, status };
}

const PLATFORM_OUTCOMES: Record<
  string,
  {
    key: "completed" | "failed" | "cancelled" | "approval" | "input";
    status: StatusKind;
  }
> = {
  "task.completed": { key: "completed", status: "done" },
  "task.failed": { key: "failed", status: "failed" },
  "task.cancelled": { key: "cancelled", status: "cancelled" },
  "approval.requested": { key: "approval", status: "attention" },
  "input.request": { key: "input", status: "attention" },
};

/** What a platform event says about its task; null for a kind the platform does not write. */
export function platformOutcome(kind: string) {
  return PLATFORM_OUTCOMES[kind] ?? null;
}

export interface ProcessingProgress {
  done: number;
  total: number;
  tasks: number;
  skipped: number;
  errors: number;
}

export function processingProgress(p: Processing): ProcessingProgress {
  return {
    done: p.reacted,
    total: Math.max(p.subscribers ?? 0, p.reacted),
    tasks: p.tasks?.length ?? 0,
    skipped: p.skipped,
    errors: p.errors,
  };
}

/** An event that arrived live: on top once, by sequence; a repeat takes its newer state. */
export function applyRecorded(
  events: FeedEventResponse[],
  item: FeedEventResponse
): FeedEventResponse[] {
  const index = events.findIndex((e) => e.event_id === item.event_id);
  if (index >= 0) {
    const known = events[index];
    if (
      known.processing.status === item.processing.status &&
      known.processing.reacted === item.processing.reacted &&
      (known.processing.tasks?.length ?? 0) ===
        (item.processing.tasks?.length ?? 0)
    ) {
      return events;
    }
    return events.map((e, i) => (i === index ? item : e));
  }
  const next = [...events, item];
  next.sort((a, b) => b.sequence - a.sequence);
  return next;
}

export function applyProcessing(
  events: FeedEventResponse[],
  eventId: string,
  processing: Processing
): FeedEventResponse[] {
  if (!events.some((e) => e.event_id === eventId)) return events;
  return events.map((e) => (e.event_id === eventId ? { ...e, processing } : e));
}

export interface DayGroup {
  /** The day as the viewer's zone has it; one per group. */
  key: string;
  /** Its first event's time, to name the day by. */
  date: Date;
  relative: "today" | "yesterday" | null;
  events: FeedEventResponse[];
}

const DAY_KEY = { year: "numeric", month: "2-digit", day: "2-digit" } as const;

/** The day an event arrived, in the formatter's zone. */
export function dayKey(event: FeedEventResponse, format: DateFormatter) {
  return format.dateTime(new Date(event.received_at), DAY_KEY);
}

/** The events by the day they arrived in the formatter's zone, in the order given. */
export function dayGroups(
  events: FeedEventResponse[],
  now: Date,
  format: DateFormatter
): DayGroup[] {
  const dayOf = (date: Date) => format.dateTime(date, DAY_KEY);
  const today = dayOf(now);
  const yesterday = dayOf(new Date(now.getTime() - 86_400_000));
  const groups: DayGroup[] = [];
  for (const event of events) {
    const date = new Date(event.received_at);
    const key = dayOf(date);
    let group = groups[groups.length - 1];
    if (!group || group.key !== key) {
      group = {
        key,
        date,
        relative:
          key === today ? "today" : key === yesterday ? "yesterday" : null,
        events: [],
      };
      groups.push(group);
    }
    group.events.push(event);
  }
  return groups;
}

/** The event `step` rows away from `current`; the first one when nothing is open. */
export function neighbourEvent(
  events: FeedEventResponse[],
  current: string | undefined,
  step: 1 | -1
): string | undefined {
  if (current === undefined) return events[0]?.event_id;
  const index = events.findIndex((e) => e.event_id === current);
  if (index < 0) return events[0]?.event_id;
  return events[index + step]?.event_id;
}

/** A wait as one short unit: `3s`, `2m`, `3h`, `2d`. */
export function shortAge(ms: number): string {
  const seconds = Math.max(0, Math.floor(ms / 1000));
  if (seconds < 60) return `${seconds}s`;
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) return `${minutes}m`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours}h`;
  return `${Math.floor(hours / 24)}d`;
}
