import { describe, expect, it, vi } from "vitest";
import type { PageAnswer } from "./live-page";
import { answerCache, recordsOf } from "./page-reads";

const ok = (data: unknown): PageAnswer => ({ ok: true, data });

describe("answerCache", () => {
  it("reads once for two screens, and again when asked or when it is old", async () => {
    let time = 0;
    const read = answerCache(100, 10, () => time);
    const ask = vi.fn(async () => ok(1));
    const first = read("a", ask, false);
    expect(read("a", ask, false)).toBe(first);
    await first;
    time = 50;
    expect((await read("a", ask, false)).at).toBe(0);
    expect(ask).toHaveBeenCalledTimes(1);
    expect((await read("a", ask, true)).at).toBe(50);
    time = 200;
    await read("a", ask, false);
    expect(ask).toHaveBeenCalledTimes(3);
  });

  it("keeps no refusal and no failure", async () => {
    const read = answerCache(100, 10, () => 0);
    await read("a", async () => ({ ok: false, error: "Sign in" }), false);
    expect((await read("a", async () => ok(1), false)).answer).toEqual(ok(1));
    await expect(
      read("b", () => Promise.reject(new Error("gone")), false)
    ).rejects.toThrow("gone");
    expect((await read("b", async () => ok(2), false)).answer).toEqual(ok(2));
  });

  it("forgets the oldest past its size", async () => {
    const read = answerCache(100, 2, () => 0);
    const ask = vi.fn(async () => ok(1));
    for (const key of ["a", "b", "c", "c", "a"]) await read(key, ask, false);
    expect(ask).toHaveBeenCalledTimes(4);
  });
});

describe("recordsOf", () => {
  it("finds the longest list of records", () => {
    const rows = [{ n: 1 }, { n: 2 }];
    expect(recordsOf({ total: 2, labels: [{ x: 1 }], rows })).toBe(rows);
    expect(recordsOf(rows)).toBe(rows);
    expect(recordsOf({ names: ["a"], none: [] })).toBeNull();
    expect(recordsOf("text")).toBeNull();
  });
});
