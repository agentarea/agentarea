import { describe, expect, it } from "vitest";
import type { DashboardResponse } from "@/api/client";
import {
  byAttention,
  notableWeekChange,
  summarizeWorkspace,
  totalByDay,
  totalTasksByDay,
  type WorkspaceSummary,
} from "./portfolio";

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
    daily_tasks: [],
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

describe("byAttention", () => {
  const row = (
    state: WorkspaceSummary["state"],
    spendMtd: number
  ): WorkspaceSummary => ({
    ...summarizeWorkspace(dashboard(), NOW),
    state,
    spendMtd,
  });

  it("puts trouble first, then the biggest spender", () => {
    const rows = [
      row("idle", 90),
      row("working", 5),
      null,
      row("waiting", 1),
      row("working", 50),
      row("failing", 0),
    ];
    expect(
      rows.sort(byAttention).map((r) => r && `${r.state} ${r.spendMtd}`)
    ).toEqual([
      "failing 0",
      "waiting 1",
      null,
      "working 50",
      "working 5",
      "idle 90",
    ]);
  });
});

describe("totalByDay", () => {
  it("adds businesses up by date, whatever order they come in", () => {
    expect(
      totalByDay([
        [
          { date: "2026-12-19", usd: 1 },
          { date: "2026-12-20", usd: 2 },
        ],
        [{ date: "2026-12-20", usd: 3 }],
        [{ date: "2026-12-18", usd: 4 }],
      ])
    ).toEqual([
      { date: "2026-12-18", usd: 4 },
      { date: "2026-12-19", usd: 1 },
      { date: "2026-12-20", usd: 5 },
    ]);
  });
});

describe("totalTasksByDay", () => {
  it("adds up done and failed apart, day by day in order", () => {
    expect(
      totalTasksByDay([
        [
          { date: "2026-12-19", done: 2, failed: 1 },
          { date: "2026-12-20", done: 0, failed: 0 },
        ],
        [
          { date: "2026-12-20", done: 4, failed: 2 },
          { date: "2026-12-18", done: 1, failed: 0 },
        ],
      ])
    ).toEqual([
      { date: "2026-12-18", done: 1, failed: 0 },
      { date: "2026-12-19", done: 2, failed: 1 },
      { date: "2026-12-20", done: 4, failed: 2 },
    ]);
  });
});

describe("notableWeekChange", () => {
  const days = (...usd: number[]) =>
    usd.map((v, i) => ({ date: String(i).padStart(2, "0"), usd: v }));
  const week = (v: number) => Array<number>(7).fill(v);

  it("compares full weeks and leaves today out", () => {
    const grew = days(...week(1), ...week(3), 0);
    expect(notableWeekChange(grew, grew)).toBe(3);
    const fell = days(...week(2), ...week(1), 100);
    expect(notableWeekChange(fell, fell)).toBe(0.5);
  });

  it("keeps quiet about small swings, and about cents beside dollars", () => {
    const steady = days(...week(10), ...week(12), 0);
    expect(notableWeekChange(steady, steady)).toBeNull();
    const cents = days(...week(0.01), ...week(0), 0);
    const everyone = days(...week(3), ...week(3), 0);
    expect(notableWeekChange(cents, everyone)).toBeNull();
  });

  it("has nothing to say without an earlier week", () => {
    const fresh = days(...week(0), ...week(3), 0);
    expect(notableWeekChange(fresh, fresh)).toBeNull();
    expect(notableWeekChange(days(1, 2, 3), days(1, 2, 3))).toBeNull();
  });
});
