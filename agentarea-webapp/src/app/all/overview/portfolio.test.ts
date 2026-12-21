import { describe, expect, it } from "vitest";
import type { DashboardResponse } from "@/api/client";
import { summarizeWorkspace } from "./portfolio";

const NOW = new Date("2026-12-20T12:00:00Z");

function dashboard(over: Partial<DashboardResponse> = {}): DashboardResponse {
  return {
    active_tasks: [],
    blockers: {
      awaiting_continuation: [],
      blocked_24h: [],
      failed_24h: [],
      hitl: [],
      wallet_exhausted: [],
    },
    daily_spend: [],
    health: { connections: [], triggers: [] },
    recent_tasks: [],
    schedule: {} as DashboardResponse["schedule"],
    spend: {
      cap_usd: null,
      mtd_usd: "12.5",
      pct_of_cap: null,
      projected_eom_usd: "30",
      today_usd: "1",
    },
    top_agents: [],
    usage: null,
    ...over,
  };
}

const task = (status: string, finished_at: string | null) => ({
  agent_id: "a",
  cost_usd: null,
  finished_at,
  started_at: null,
  status,
  task_id: `t-${finished_at}`,
  title: "x",
});

const failed = {
  agent_id: "a",
  error: "boom",
  occurred_at: "2026-12-20T10:00:00Z",
  task_id: "f",
};
const hitl = {
  agent_id: "a",
  created_at: "2026-12-20T10:00:00Z",
  description: "d",
  status: "waiting_for_approval",
  task_id: "h",
};

describe("summarizeWorkspace", () => {
  it("is idle with nothing finished in the last week", () => {
    const s = summarizeWorkspace(
      dashboard({ recent_tasks: [task("completed", "2026-12-01T00:00:00Z")] }),
      NOW
    );
    expect(s.state).toBe("idle");
    expect(s.lastFinishedAt).toBe("2026-12-01T00:00:00Z");
    expect(s.spendMtd).toBe(12.5);
    expect(s.projectedEom).toBe(30);
  });

  it("is working when a task finished this week or one runs now", () => {
    expect(
      summarizeWorkspace(
        dashboard({
          recent_tasks: [task("completed", "2026-12-19T00:00:00Z")],
        }),
        NOW
      ).state
    ).toBe("working");
    expect(
      summarizeWorkspace(
        dashboard({ active_tasks: [task("running", null)] }),
        NOW
      ).state
    ).toBe("working");
  });

  it("waits on a person before it is merely working", () => {
    const s = summarizeWorkspace(
      dashboard({
        active_tasks: [task("running", null)],
        blockers: {
          ...dashboard().blockers,
          hitl: [hitl],
          awaiting_continuation: [hitl],
        },
      }),
      NOW
    );
    expect(s.state).toBe("waiting");
    expect(s.waiting).toBe(2);
  });

  it("fails on a failed run, ahead of everything else", () => {
    const s = summarizeWorkspace(
      dashboard({
        blockers: {
          ...dashboard().blockers,
          hitl: [hitl],
          failed_24h: [failed],
        },
      }),
      NOW
    );
    expect(s.state).toBe("failing");
    expect(s.failures).toBe(1);
  });

  it("counts a broken connection without calling the business failing", () => {
    const s = summarizeWorkspace(
      dashboard({
        health: {
          connections: [
            {
              at: null,
              error: null,
              instance_id: "c",
              name: "Linear",
              reason: "verification_failed",
            },
          ],
          triggers: [],
        },
      }),
      NOW
    );
    expect(s.broken).toBe(1);
    expect(s.state).toBe("idle");
  });

  it("takes the newest finish among recent tasks", () => {
    const s = summarizeWorkspace(
      dashboard({
        recent_tasks: [
          task("failed", "2026-12-18T00:00:00Z"),
          task("completed", "2026-12-19T00:00:00Z"),
          task("completed", null),
        ],
      }),
      NOW
    );
    expect(s.lastFinishedAt).toBe("2026-12-19T00:00:00Z");
  });
});
