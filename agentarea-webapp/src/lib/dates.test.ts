import { createFormatter } from "next-intl";
import { describe, expect, it } from "vitest";
import { formatDate, relativeTime, utcTitle } from "./dates";

const en = (timeZone: string) => createFormatter({ locale: "en", timeZone });
const now = new Date("2026-12-01T12:00:00Z");

describe("formatDate", () => {
  it("names the day in the formatter's zone", () => {
    expect(formatDate(en("UTC"), "2026-10-01T23:30:00Z")).toBe("Oct 1, 2026");
    expect(formatDate(en("Asia/Tbilisi"), "2026-10-01T23:30:00Z")).toBe(
      "Oct 2, 2026"
    );
  });

  it("reads an offsetless server time as UTC", () => {
    expect(formatDate(en("UTC"), "2026-10-19T10:00:00", "time")).toBe("10:00");
  });

  it("is on the 24-hour clock in English too", () => {
    expect(formatDate(en("UTC"), "2026-10-19T21:02:00Z", "time")).toBe("21:02");
  });

  it("gives a dash for no date or a bad one", () => {
    expect(formatDate(en("UTC"), null)).toBe("—");
    expect(formatDate(en("UTC"), "not a time", "time")).toBe("—");
  });
});

describe("utcTitle", () => {
  const iso = "2026-10-19T10:00:00Z";

  it("gives the zone's full time with UTC beside it", () => {
    const title = utcTitle(en("Europe/Berlin"), iso);
    expect(title).toContain("12:00:00");
    expect(title).toContain("10:00:00 UTC");
  });

  it("says it once when the zone is UTC", () => {
    expect(utcTitle(en("UTC"), iso)).toBe(formatDate(en("UTC"), iso, "full"));
  });
});

describe("relativeTime", () => {
  const f = en("UTC");

  it("says how long ago in the largest unit that fits", () => {
    expect(relativeTime(f, "2026-12-01T11:59:40Z", now)).toBe("now");
    expect(relativeTime(f, "2026-12-01T11:55:00Z", now)).toBe("5 min. ago");
    expect(relativeTime(f, "2026-12-01T09:00:00Z", now)).toBe("3 hr. ago");
    expect(relativeTime(f, "2026-11-29T12:00:00Z", now)).toBe("2 days ago");
  });

  it("gives an old date as a date in the formatter's zone", () => {
    expect(relativeTime(f, "2026-10-01T12:00:00Z", now)).toBe("Oct 1");
    expect(relativeTime(en("Asia/Tbilisi"), "2026-10-01T23:30:00Z", now)).toBe(
      "Oct 2"
    );
    expect(relativeTime(f, "2025-10-01T12:00:00Z", now)).toBe("Oct 1, 2025");
  });

  it("returns null for a date it cannot read", () => {
    expect(relativeTime(f, "not a date", now)).toBeNull();
  });
});
