import type { FeedEventResponse } from "@/api/client/types.gen";
import {
  eventFate,
  PLATFORM_SOURCE_TYPE,
  platformOutcome,
  type EventFate,
} from "@/lib/eventFeed";
import type { StatusKind } from "@/lib/status";

/** Events of the feed that tell of one thing, read as one row. */
export interface FeedStory {
  /** Its first event's id: it stays as new events join. */
  id: string;
  /** Oldest first. */
  events: FeedEventResponse[];
  /** What the row is about: what came from outside, or the agent's last task. */
  subject: FeedEventResponse;
  /** The last thing an agent said since the subject arrived. */
  reply: FeedEventResponse | null;
}

export type StoryFate =
  | EventFate
  | { key: "outcome"; outcome: NonNullable<ReturnType<typeof platformOutcome>> }
  | {
      key: "mixed";
      /** The one that most needs a look. */
      status: StatusKind;
      counts: { status: StatusKind; count: number }[];
    };

const URGENCY: StatusKind[] = ["failed", "attention", "done", "cancelled"];

export function isPlatformEvent(event: FeedEventResponse): boolean {
  return event.source_type === PLATFORM_SOURCE_TYPE;
}

/** Everything one cause led to carries the same correlation. */
function chainOf(event: FeedEventResponse): string {
  return event.correlation_id ?? event.event_id;
}

/**
 * What an event shares with the others of its story: its cause, and within a
 * day the session it belongs to or, from a source that names none, what it is
 * about.
 */
function keysOf(event: FeedEventResponse, day: string): string[] {
  const keys = [JSON.stringify(["chain", chainOf(event)])];
  if (isPlatformEvent(event)) return keys;
  const source = event.source_id ?? event.stream_id;
  if (event.session_key) {
    keys.push(JSON.stringify(["session", day, source, event.session_key]));
  } else if (event.summary) {
    keys.push(JSON.stringify(["about", day, source, event.summary]));
  }
  return keys;
}

function story(events: FeedEventResponse[]): FeedStory {
  const sorted = events.toSorted((a, b) => a.sequence - b.sequence);
  const newest = sorted[sorted.length - 1];
  const outside = sorted.filter((e) => !isPlatformEvent(e));
  const last = outside[outside.length - 1];
  if (!last) {
    return {
      id: sorted[0].event_id,
      events: sorted,
      subject: newest,
      reply: null,
    };
  }
  // A forward repeats its cause: the row is about the cause.
  const subject = outside
    .filter((e) => chainOf(e) === chainOf(last))
    .reduce((a, b) => (b.depth < a.depth ? b : a));
  const reply = sorted.findLast(
    (e) => isPlatformEvent(e) && chainOf(e) === chainOf(subject)
  );
  return {
    id: sorted[0].event_id,
    events: sorted,
    subject,
    reply: reply ?? null,
  };
}

/**
 * Whether an unfolded event would only say its story's title again: the one
 * thing from outside it is about.
 */
export function repeatsTitle(
  { events, subject }: Pick<FeedStory, "events" | "subject">,
  event: FeedEventResponse
): boolean {
  return (
    !isPlatformEvent(event) &&
    events.every((e) => isPlatformEvent(e) || e.summary === subject.summary)
  );
}

/** The agent whose tasks are all the story holds; null when something came from outside. */
function agentAlone(events: readonly FeedEventResponse[]): string | null {
  const sender = events[0].sender ?? null;
  return events.every((e) => isPlatformEvent(e) && e.sender === sender)
    ? sender
    : null;
}

/**
 * The feed's events as stories, the one with the newest event first: what one
 * cause led to, one session's events of a day, what a source says of the same
 * thing that day, and an agent's tasks in a row.
 */
export function feedStories(
  events: readonly FeedEventResponse[],
  dayOf: (event: FeedEventResponse) => string
): FeedStory[] {
  const parent = new Map<string, string>();
  const find = (key: string): string => {
    let root = key;
    for (let up = parent.get(root); up && up !== root; up = parent.get(root)) {
      root = up;
    }
    parent.set(key, root);
    return root;
  };
  for (const event of events) {
    const [first, ...rest] = keysOf(event, dayOf(event));
    for (const key of rest) parent.set(find(key), find(first));
  }

  const joined = new Map<string, FeedEventResponse[]>();
  for (const event of events) {
    const root = find(keysOf(event, dayOf(event))[0]);
    const group = joined.get(root);
    if (group) group.push(event);
    else joined.set(root, [event]);
  }
  const newestOf = (group: FeedEventResponse[]) =>
    group.reduce((a, b) => (b.sequence > a.sequence ? b : a));
  const groups = [...joined.values()].sort(
    (a, b) => newestOf(b).sequence - newestOf(a).sequence
  );

  const folded: FeedEventResponse[][] = [];
  for (const group of groups) {
    const above = folded[folded.length - 1];
    const agent = agentAlone(group);
    if (
      above &&
      agent !== null &&
      agentAlone(above) === agent &&
      dayOf(newestOf(above)) === dayOf(newestOf(group))
    ) {
      above.push(...group);
    } else {
      folded.push([...group]);
    }
  }
  return folded.map(story);
}

/** How many separate causes the story holds: an agent's tasks in a row. */
export function storyChains(story: FeedStory): number {
  return new Set(story.events.map(chainOf)).size;
}

/** What became of the story, as its row says it. */
export function storyFate(story: FeedStory): StoryFate {
  const { subject, reply } = story;
  if (!isPlatformEvent(subject)) {
    const fate = eventFate(subject.processing);
    // Its tasks' state is current; a task's last event may be behind it.
    if (fate.key === "tasks") return fate;
    const outcome = reply && platformOutcome(reply.kind);
    return outcome ? { key: "outcome", outcome } : fate;
  }
  const last = new Map(story.events.map((e) => [chainOf(e), e.kind]));
  const outcomes = [...last.values()].flatMap(
    (kind) => platformOutcome(kind) ?? []
  );
  if (outcomes.length === 0) return { key: "nobody" };
  if (outcomes.length === 1) return { key: "outcome", outcome: outcomes[0] };
  const counts = URGENCY.flatMap((status) => {
    const count = outcomes.filter((o) => o.status === status).length;
    return count > 0 ? [{ status, count }] : [];
  });
  return { key: "mixed", status: counts[0].status, counts };
}

const TABLE_RULE = /\|(?:\s*:?-{3,}:?\s*\|)+/g;

/** An agent's Markdown answer as the one plain line a row has room for. */
export function plainSummary(text: string): string {
  const cells = text.replace(TABLE_RULE, " ");
  return (cells === text ? text : cells.replace(/(^|\s)\|(?=\s|$)/g, "$1"))
    .replace(/!?\[([^\]]*)\]\([^)]*\)/g, "$1")
    .replace(/(\*\*|__)(?=\S)(.+?)\1/g, "$2")
    .replace(/`+/g, "")
    .replace(/(^|\s)#{1,6}(?=\s)/g, "$1")
    .replace(/\s+/g, " ")
    .trim();
}
