import { describe, expect, it } from "vitest";
import type { DashboardTask } from "@/api/client";
import { agentsWork } from "./summary";

const task = (
  id: string,
  agent: string,
  started: string,
  finished: string | null = null
): DashboardTask => ({
  task_id: id,
  agent_id: agent,
  agent_name: agent,
  title: id,
  status: finished ? "completed" : "running",
  started_at: started,
  finished_at: finished,
  cost_usd: null,
});
const none = { blocked_24h: [], failed_24h: [] };
const ids = (rows: { taskId: string }[]) => rows.map((r) => r.taskId);

describe("agentsWork", () => {
  it("keeps one line per agent, its latest task", () => {
    const recent = [
      task("old", "a", "2026-12-01T00:00:00Z", "2026-12-01T01:00:00Z"),
      task("new", "a", "2026-12-02T00:00:00Z", "2026-12-02T01:00:00Z"),
      task("other", "b", "2026-12-01T00:00:00Z", "2026-12-01T02:00:00Z"),
    ];
    expect(ids(agentsWork([], recent, none))).toEqual(["new", "other"]);
  });

  it("puts an agent at work first, whatever it finished since", () => {
    const active = [task("run", "a", "2026-12-01T00:00:00Z")];
    const recent = [
      task("done", "a", "2026-12-02T00:00:00Z", "2026-12-02T01:00:00Z"),
      task("b", "b", "2026-12-03T00:00:00Z", "2026-12-03T01:00:00Z"),
    ];
    expect(ids(agentsWork(active, recent, none))).toEqual(["run", "b"]);
  });

  it("counts a failure of today as the agent's latest", () => {
    const recent = [
      task("done", "a", "2026-12-02T00:00:00Z", "2026-12-02T01:00:00Z"),
    ];
    const failed = {
      task_id: "failed",
      agent_id: "a",
      agent_name: "a",
      error: "Model refused\nstack",
      occurred_at: "2026-12-02T02:00:00Z",
    };
    const [row] = agentsWork([], recent, {
      blocked_24h: [],
      failed_24h: [failed],
    });
    expect(row).toMatchObject({
      taskId: "failed",
      status: "failed",
      title: "Model refused",
    });
  });
});
