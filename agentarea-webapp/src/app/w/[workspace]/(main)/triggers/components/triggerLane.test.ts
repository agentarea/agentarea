import { describe, expect, it } from "vitest";
import { getTriggerHealth, getTriggerLane } from "./triggerDisplay";

describe("which lane an automation belongs to", () => {
  it("keeps a schedule on the clock", () => {
    expect(getTriggerLane({ trigger_type: "cron" })).toBe("schedule");
  });

  it("reads a trigger on a stream a channel source feeds as a channel", () => {
    expect(getTriggerLane({ trigger_type: "stream", channel: true })).toBe(
      "channel"
    );
  });

  it("keeps a webhook trigger out of the channels even when it continues sessions", () => {
    expect(
      getTriggerLane({
        trigger_type: "stream",
        channel: false,
        session: { continue: true },
      })
    ).toBe("event");
  });
});

describe("a trigger whose configurer left", () => {
  it("reads as needing a new owner, not merely paused", () => {
    expect(getTriggerHealth({ is_active: false, status: "needs_owner" })).toBe(
      "needs_owner"
    );
  });

  it("sits in the event lane when it listens to a stream", () => {
    expect(getTriggerLane({ trigger_type: "stream" })).toBe("event");
  });
});
