import { describe, expect, it } from "vitest";
import { reduceState } from "@/lib/events/reducer";
import { continuesClosedConversation } from "./routeComposerMessage";

describe("continuesClosedConversation", () => {
  it("continues a stopped or failed task's conversation in a new run", () => {
    for (const terminal of ["task.cancelled", "task.failed"]) {
      const state = reduceState([
        { eventType: "task.started", data: { task_id: "task-a" } },
        { eventType: terminal, data: {} },
      ]);

      expect(continuesClosedConversation(state)).toBe(true);
    }
  });

  it("does not continue a task that completed", () => {
    const state = reduceState([
      { eventType: "task.started", data: { task_id: "task-a" } },
      { eventType: "task.completed", data: { result: "Delivered" } },
    ]);

    expect(continuesClosedConversation(state)).toBe(false);
  });
});
