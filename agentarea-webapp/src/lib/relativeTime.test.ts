import { describe, expect, it } from "vitest";
import { relativeTime } from "./relativeTime";

const now = new Date("2026-12-01T12:00:00Z");

describe("relativeTime", () => {
  it("says how long ago in the largest unit that fits", () => {
    expect(relativeTime("2026-12-01T11:59:40Z", now, "en")).toBe("now");
    expect(relativeTime("2026-12-01T11:55:00Z", now, "en")).toBe("5 min. ago");
    expect(relativeTime("2026-12-01T09:00:00Z", now, "en")).toBe("3 hr. ago");
    expect(relativeTime("2026-11-29T12:00:00Z", now, "en")).toBe("2 days ago");
  });

  it("gives an old date as a date", () => {
    expect(relativeTime("2026-10-01T12:00:00Z", now, "en")).toBe("Oct 1");
  });

  it("returns null for a date it cannot read", () => {
    expect(relativeTime("not a date", now, "en")).toBeNull();
  });
});
