import { describe, expect, it } from "vitest";
import {
  browserActions,
  keyAction,
  takeAction,
  type BrowserAction,
} from "./task-browser";

const press = (key: string, held: Partial<Record<string, boolean>> = {}) =>
  keyAction({
    key,
    ctrlKey: false,
    metaKey: false,
    altKey: false,
    shiftKey: false,
    ...held,
  });

describe("keyAction", () => {
  it("types characters of any alphabet and presses named keys", () => {
    expect(press("ж")).toEqual({ type: "text", text: "ж" });
    expect(press("A", { shiftKey: true })).toEqual({ type: "text", text: "A" });
    expect(press("Enter")).toEqual({ type: "key", key: "Enter" });
    expect(press("Tab", { shiftKey: true })).toEqual({
      type: "key",
      key: "Shift+Tab",
    });
  });

  it("turns Command into Control and leaves paste to the paste event", () => {
    expect(press("a", { metaKey: true })).toEqual({
      type: "key",
      key: "Control+a",
    });
    expect(press("v", { metaKey: true })).toBeNull();
    expect(press("Shift", { shiftKey: true })).toBeNull();
  });
});

describe("takeAction", () => {
  it("joins letters typed in a row and keeps the order around them", () => {
    const queue: BrowserAction[] = [
      { type: "text", text: "a" },
      { type: "text", text: "b" },
      { type: "key", key: "Enter" },
      { type: "text", text: "c" },
    ];
    expect(takeAction(queue)).toEqual({ type: "text", text: "ab" });
    expect(takeAction(queue)).toEqual({ type: "key", key: "Enter" });
    expect(takeAction(queue)).toEqual({ type: "text", text: "c" });
    expect(takeAction(queue)).toBeUndefined();
  });

  it("adds up turns of the wheel", () => {
    const queue: BrowserAction[] = [
      { type: "scroll", x: 1, y: 1, dy: 100 },
      { type: "scroll", x: 2, y: 2, dy: 50 },
    ];
    expect(takeAction(queue)).toEqual({ type: "scroll", x: 2, y: 2, dy: 150 });
  });
});

describe("browserActions", () => {
  it("reads them from the tool's schema and none from another", () => {
    const type = { enum: ["click", "open"] };
    expect(
      browserActions({
        type: "object",
        properties: { action: { properties: { type } } },
      })
    ).toEqual(["click", "open"]);
    expect(browserActions({ type: "object" })).toEqual([]);
  });
});
