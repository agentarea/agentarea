import { describe, expect, it } from "vitest";
import { formatElapsed, parseSeconds } from "./elapsed";

describe("formatElapsed", () => {
  it("drops the units a person no longer reads at each scale", () => {
    expect(formatElapsed(45_400)).toBe("45 sec");
    expect(formatElapsed(1_207_800)).toBe("20 min");
    expect(formatElapsed(65 * 60_000)).toBe("1 hr 5 min");
    expect(formatElapsed(2 * 3_600_000)).toBe("2 hr");
    expect(formatElapsed(26 * 3_600_000)).toBe("1 day 2 hr");
  });

  it("speaks the viewer's language", () => {
    expect(formatElapsed(1_207_800, "ru")).toBe("20 мин");
  });
});

describe("parseSeconds", () => {
  it("reads the backend's seconds and nothing else", () => {
    expect(parseSeconds("1207.8s")).toBe(1_207_800);
    expect(parseSeconds(1207.8)).toBe(1_207_800);
    expect(parseSeconds("N/A")).toBeNull();
    expect(parseSeconds(undefined)).toBeNull();
  });
});
