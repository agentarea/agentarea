import { describe, expect, it } from "vitest";
import type { Part } from "@/lib/events/contract";
import {
  messagesFrom,
  unshownMessages,
  type SentMessage,
} from "./sentMessages";

const said = (id: string, sender: Record<string, unknown>): Part => ({
  partId: id,
  kind: "message",
  eventType: "message.received",
  data: { content: id, sender },
});
const me = { type: "user", id: "u1" };
const sent = (id: string, after: number): SentMessage => ({
  id,
  content: id,
  sentAt: "2026-12-15T10:00:00Z",
  after,
});

describe("unshownMessages", () => {
  it("shows a sent message until a message of its sender arrives after it", () => {
    const before = [said("task", me)];
    const message = sent("hi", messagesFrom(before, "u1"));
    expect(unshownMessages([message], before, "u1")).toEqual([message]);
    expect(
      unshownMessages([message], [...before, said("hi", me)], "u1")
    ).toEqual([]);
  });

  it("is not answered by someone else's message or a stream event", () => {
    const message = sent("hi", 0);
    const others = [
      said("theirs", { type: "user", id: "u2" }),
      said("event", { type: "stream", name: "orders" }),
    ];
    expect(unshownMessages([message], others, "u1")).toEqual([message]);
  });

  it("takes arrivals in the order the messages were sent", () => {
    const first = sent("one", 0);
    const second = sent("two", 0);
    expect(unshownMessages([first, second], [said("one", me)], "u1")).toEqual([
      second,
    ]);
  });

  it("does not take a message that was already there when it was sent", () => {
    const message = sent("again", 1);
    expect(unshownMessages([message], [said("again", me)], "u1")).toEqual([
      message,
    ]);
  });
});
