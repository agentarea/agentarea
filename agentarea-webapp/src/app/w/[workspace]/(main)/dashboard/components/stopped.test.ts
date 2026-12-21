import { describe, expect, it } from "vitest";
import { firstLine, groupStopped, newestFirst } from "./stopped";

const failed = (
  task_id: string,
  agent_id: string,
  error: string | null,
  hour: number,
  description?: string
) => ({
  task_id,
  agent_id,
  error,
  description,
  occurred_at: new Date(Date.UTC(2026, 9, 2, hour)).toISOString(),
});

describe("firstLine", () => {
  it("keeps the first line and reads an empty one as missing", () => {
    expect(firstLine("Timeout\n  at fetch")).toBe("Timeout");
    expect(firstLine("\nrest")).toBeNull();
    expect(firstLine(null)).toBeNull();
  });
});

describe("groupStopped", () => {
  it("titles a row with the task's description, as the task lists do, and keeps the error as its reason", () => {
    const [group] = groupStopped(
      [],
      [failed("t1", "a1", "activity error (id 7)\ntrace", 9, "Playbook: CEO")]
    );
    expect(group).toMatchObject({
      title: "Playbook: CEO",
      reason: "activity error (id 7)",
    });
  });

  it("folds the same task failing again for one agent into one counted row, whatever ids its errors carry", () => {
    const groups = groupStopped(
      [],
      [
        failed("t1", "a1", "activity error (id 1)", 9, "Playbook: CEO"),
        failed("t2", "a1", "activity error (id 2)", 11, "Playbook: CEO"),
        failed("t3", "a1", "activity error (id 3)", 10, "Playbook: CEO"),
      ]
    );
    expect(groups).toHaveLength(1);
    expect(groups[0]).toMatchObject({
      kind: "failed",
      count: 3,
      title: "Playbook: CEO",
      reason: "activity error (id 2)",
    });
    expect(groups[0].latest.task_id).toBe("t2");
  });

  it("keeps different agents, tasks and kinds apart", () => {
    const groups = groupStopped(
      [failed("b1", "a1", null, 8, "Sync")],
      [
        failed("t1", "a1", "Timeout", 9, "Sync"),
        failed("t2", "a2", "Timeout", 10, "Sync"),
        failed("t3", "a1", "Timeout", 11, "Digest"),
      ]
    );
    expect(groups.map((g) => g.latest.task_id)).toEqual([
      "t3",
      "t2",
      "t1",
      "b1",
    ]);
    expect(groups.every((g) => g.count === 1)).toBe(true);
  });

  it("folds tasks with no description by their error", () => {
    const groups = groupStopped(
      [],
      [
        failed("t1", "a1", "Timeout\none", 9),
        failed("t2", "a1", "Timeout\ntwo", 10),
        failed("t3", "a1", null, 11),
      ]
    );
    expect(groups.map((g) => [g.title, g.reason, g.count])).toEqual([
      [null, null, 1],
      [null, "Timeout", 2],
    ]);
  });
});

describe("newestFirst", () => {
  it("puts the most recent first and the undated last, across sources", () => {
    const rows = [
      { name: "instantly", at: "2026-10-10T00:00:00Z" },
      { name: "undated", at: null },
      { name: "argocd", at: "2026-11-23T00:00:00Z" },
      { name: "linear", at: "2026-09-21T00:00:00Z" },
    ];
    expect(newestFirst(rows, (r) => r.at).map((r) => r.name)).toEqual([
      "argocd",
      "instantly",
      "linear",
      "undated",
    ]);
  });
});
