import { describe, expect, it } from "vitest";
import { isPlainClick, neighbourId, taskIdFromHref } from "./task-peek";

const ID = "5a19fe1e-9250-44ef-8199-2a91ed7ca595";

describe("taskIdFromHref", () => {
  it("names the task of a link to its page", () => {
    expect(taskIdFromHref(`/tasks/${ID}`)).toBe(ID);
  });

  it("leaves every other link alone", () => {
    for (const href of [
      `/tasks/${ID}/files`,
      `/tasks/${ID}?file=a.md`,
      "/tasks/saved",
      "/tasks/upcoming",
      `/w/acme/tasks/${ID}`,
      `/triggers/${ID}`,
    ]) {
      expect(taskIdFromHref(href)).toBeNull();
    }
  });
});

describe("isPlainClick", () => {
  const click = {
    button: 0,
    metaKey: false,
    ctrlKey: false,
    shiftKey: false,
    altKey: false,
  };

  it("lets the browser keep new-tab clicks", () => {
    expect(isPlainClick(click)).toBe(true);
    expect(isPlainClick({ ...click, metaKey: true })).toBe(false);
    expect(isPlainClick({ ...click, ctrlKey: true })).toBe(false);
    expect(isPlainClick({ ...click, button: 1 })).toBe(false);
  });
});

describe("neighbourId", () => {
  it("steps along the list and stops at its ends", () => {
    expect(neighbourId(["a", "b", "c"], "b", 1)).toBe("c");
    expect(neighbourId(["a", "b", "c"], "b", -1)).toBe("a");
    expect(neighbourId(["a", "b", "c"], "c", 1)).toBeNull();
    expect(neighbourId(["a", "b", "c"], "a", -1)).toBeNull();
    expect(neighbourId(["a", "b", "c"], "elsewhere", 1)).toBeNull();
  });
});
