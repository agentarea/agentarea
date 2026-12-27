import { describe, expect, it } from "vitest";
import type { FeedEventResponse, Processing } from "@/api/client/types.gen";
import {
  feedStories,
  plainSummary,
  repeatsTitle,
  storyFate,
} from "./feedStories";

function processing(over: Partial<Processing> = {}): Processing {
  return {
    status: "no_handlers",
    subscribers: 0,
    reacted: 0,
    skipped: 0,
    errors: 0,
    tasks: [],
    ...over,
  };
}

function event(
  sequence: number,
  over: Partial<FeedEventResponse> = {}
): FeedEventResponse {
  return {
    sequence,
    v: 1,
    event_id: `e${sequence}`,
    stream_id: "s1",
    source_id: "src1",
    source_type: "generic_webhook",
    kind: "order.paid",
    key: `k${sequence}`,
    session_key: null,
    sender: null,
    summary: null,
    received_at: "2026-12-26T10:00:00Z",
    occurred_at: "2026-12-26T10:00:00Z",
    depth: 0,
    correlation_id: `c${sequence}`,
    causation_id: null,
    attachments: 0,
    processing: processing(),
    ...over,
  };
}

const task = (
  sequence: number,
  agent: string,
  over: Partial<FeedEventResponse> = {}
) =>
  event(sequence, {
    stream_id: "platform",
    source_id: "platform",
    source_type: "platform",
    kind: "task.completed",
    sender: agent,
    depth: 1,
    ...over,
  });

const dayOf = (e: FeedEventResponse) => e.received_at.slice(0, 10);
const stories = (events: FeedEventResponse[]) => feedStories(events, dayOf);
const ids = (events: FeedEventResponse[]) =>
  stories(events).map((s) => s.events.map((e) => e.sequence));

describe("events that are one story", () => {
  it("joins a message with the task it started and the answer, oldest first", () => {
    const [story, ...rest] = stories([
      task(3, "ann", { correlation_id: "c1" }),
      event(2),
      event(1, { summary: "why?" }),
    ]);
    expect(story.events.map((e) => e.sequence)).toEqual([1, 3]);
    expect(story.subject.sequence).toBe(1);
    expect(story.reply?.sequence).toBe(3);
    expect(rest.map((s) => s.subject.sequence)).toEqual([2]);
  });

  it("joins one session's events within a day, not across days", () => {
    const session = { session_key: "alert:disk" };
    expect(
      ids([
        event(4, session),
        event(3),
        event(2, session),
        event(1, { ...session, received_at: "2026-12-25T10:00:00Z" }),
      ])
    ).toEqual([[2, 4], [3], [1]]);
  });

  it("keeps one session key of two sources apart", () => {
    expect(
      ids([
        event(2, { session_key: "x", source_id: "a" }),
        event(1, { session_key: "x", source_id: "b" }),
      ])
    ).toEqual([[2], [1]]);
  });

  it("joins what one source says of the same thing, when it names no session", () => {
    const pr = { source_type: "github", summary: "fix: a cap" };
    expect(
      ids([
        event(4, { ...pr, kind: "pull_request.closed" }),
        event(3, { ...pr, summary: "feat: b" }),
        event(1, { ...pr, kind: "pull_request.opened" }),
      ])
    ).toEqual([[1, 4], [3]]);
  });

  it("does not join events that have no summary, or people who said the same", () => {
    expect(
      ids([
        event(4),
        event(3),
        event(2, { summary: "ok", session_key: "ann" }),
        event(1, { summary: "ok", session_key: "bob" }),
      ])
    ).toEqual([[4], [3], [2], [1]]);
  });

  it("folds an agent's neighbouring tasks, not those with something between", () => {
    expect(
      ids([
        task(6, "ann"),
        task(5, "ann"),
        event(4),
        task(3, "ann"),
        task(2, "bob"),
        task(1, "bob", { received_at: "2026-12-25T10:00:00Z" }),
      ])
    ).toEqual([[5, 6], [4], [3], [2], [1]]);
  });

  it("a story moves up with its newest event and is named by its first", () => {
    const before = stories([event(2), event(1, { session_key: "x" })]);
    const after = stories([
      event(3, { session_key: "x" }),
      event(2),
      event(1, { session_key: "x" }),
    ]);
    expect(before.map((s) => s.id)).toEqual(["e2", "e1"]);
    expect(after.map((s) => s.id)).toEqual(["e1", "e2"]);
  });

  it("is about the newest of its messages, not one already answered", () => {
    const session = { session_key: "ann" };
    const [story] = stories([
      event(3, { ...session, summary: "and this?" }),
      task(2, "bot", { correlation_id: "c1" }),
      event(1, { ...session, summary: "why?" }),
    ]);
    expect(story.subject.sequence).toBe(3);
    expect(story.reply).toBeNull();
  });

  it("is about the event itself, not its forward into another stream", () => {
    const [story] = stories([
      event(2, { stream_id: "s2", correlation_id: "c1", depth: 1 }),
      event(1),
    ]);
    expect(story.subject.sequence).toBe(1);
  });
});

describe("what became of a story", () => {
  const fate = (events: FeedEventResponse[]) => storyFate(stories(events)[0]);

  it("an approval that was followed by the result no longer waits", () => {
    const c = { correlation_id: "c" };
    expect(
      fate([
        task(2, "ann", c),
        task(1, "ann", { ...c, kind: "approval.requested" }),
      ])
    ).toEqual({
      key: "outcome",
      outcome: { key: "completed", status: "done" },
    });
  });

  it("takes the live state of the tasks a message started over their last event", () => {
    expect(
      fate([
        task(2, "ann", { correlation_id: "c1", kind: "approval.requested" }),
        event(1, {
          processing: processing({
            status: "handled",
            reacted: 1,
            tasks: [{ id: "t", status: "running" }],
          }),
        }),
      ])
    ).toEqual({ key: "tasks", count: 1, status: "running" });
  });

  it("counts an agent's tasks by how each ended, the worst first", () => {
    expect(
      fate([
        task(4, "ann", { kind: "task.cancelled" }),
        task(3, "ann"),
        task(2, "ann", { correlation_id: "c3", kind: "approval.requested" }),
        task(1, "ann", { kind: "task.failed" }),
      ])
    ).toEqual({
      key: "mixed",
      status: "failed",
      counts: [
        { status: "failed", count: 1 },
        { status: "done", count: 1 },
        { status: "cancelled", count: 1 },
      ],
    });
  });

  it("says nothing of an event nobody takes", () => {
    expect(fate([event(1)])).toEqual({ key: "nobody" });
  });
});

describe("an unfolded story", () => {
  const untitled = (events: FeedEventResponse[]) => {
    const [story] = stories(events);
    return story.events.map((e) => repeatsTitle(story, e));
  };

  it("does not say again the one thing it is about", () => {
    expect(
      untitled([
        event(1, { summary: "Order 7 paid", correlation_id: "c1" }),
        task(2, "a", { summary: "Shipped", correlation_id: "c1" }),
      ])
    ).toEqual([true, false]);
  });

  it("keeps every message of a session", () => {
    expect(
      untitled([
        event(1, { summary: "Hi", session_key: "chat" }),
        event(2, { summary: "And tomorrow?", session_key: "chat" }),
      ])
    ).toEqual([false, false]);
  });

  it("keeps an agent's name on each of its tasks", () => {
    expect(
      untitled([
        task(1, "a", { summary: "One" }),
        task(2, "a", { summary: "Two" }),
      ])
    ).toEqual([false, false]);
  });
});

describe("a summary on one line", () => {
  it("drops the markup an agent writes and keeps the words", () => {
    expect(
      plainSummary(
        "**Done:** `a_b.md` saved. ## Next | x | y | |---|---| ``` out ``` [file](https://x.y/z)"
      )
    ).toBe("Done: a_b.md saved. Next x y out file");
  });

  it("leaves what is not markup", () => {
    expect(plainSummary("fix(runs): a #12 cap * 2 | why?")).toBe(
      "fix(runs): a #12 cap * 2 | why?"
    );
  });
});
