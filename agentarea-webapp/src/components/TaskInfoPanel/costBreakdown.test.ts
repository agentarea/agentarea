import { describe, expect, it } from "vitest";
import type { TaskCost } from "@/api/client/types.gen";
import type { Delegation } from "@/lib/events/delegation";
import { costBreakdown, spentOnTools } from "./costBreakdown";

const cost: TaskCost = {
  task_id: "root",
  currency: "USD",
  total: 5.05,
  charged: 4.75,
  own_keys: 0.3,
  models: [
    {
      name: "openai/gpt-x",
      model_instance_id: "mi-1",
      payer: "platform",
      calls: 2,
      tokens: 150,
      amount: 2,
    },
    {
      name: "openai/gpt-x",
      model_instance_id: "mi-2",
      payer: "workspace",
      calls: 1,
      tokens: 10,
      amount: 0.3,
    },
  ],
  tools: [
    {
      name: "search",
      server: "Search",
      connection_id: "conn-1",
      calls: 2,
      failed: 0,
      amount: 0.5,
    },
    {
      name: "shell",
      server: null,
      connection_id: null,
      calls: 4,
      failed: 1,
      amount: 0,
    },
  ],
  subtasks: [
    {
      task_id: "child-a",
      agent_id: "agent-a",
      agent_name: null,
      status: "completed",
      total: 2.25,
      charged: 2.25,
      own_keys: 0,
      models: [
        {
          name: "m2",
          model_instance_id: null,
          payer: "platform",
          calls: 1,
          tokens: 30,
          amount: 2,
        },
      ],
      tools: [
        {
          name: "t2",
          server: null,
          connection_id: null,
          calls: 1,
          failed: 0,
          amount: 0.25,
        },
      ],
    },
    {
      task_id: "child-b",
      agent_id: "agent-b",
      agent_name: "Reviewer",
      status: "failed",
      total: 0,
      charged: 0,
      own_keys: 0,
      models: [],
      tools: [],
    },
  ],
};

const producer: Delegation = {
  agentId: "agent-a",
  agentName: "Producer",
  message: null,
  childTaskId: "child-a",
  status: "completed",
  reserved: 10,
  spent: 2.25,
  error: null,
  remote: false,
};

describe("costBreakdown", () => {
  it("folds an agent's models into one usage: names, calls, tokens, amount", () => {
    const b = costBreakdown(cost, [producer]);
    expect(b.own.usage).toEqual({
      models: ["gpt-x"],
      calls: 3,
      tokens: 160,
      amount: 2.3,
    });
    expect(b.own.tools.map((t) => [t.name, t.calls, t.amount])).toEqual([
      ["search", 2, 0.5],
      ["shell", 4, 0],
    ]);
    expect(b.own.total).toBeCloseTo(2.8);
  });

  it("names a subtask by its agent, else by its delegation event", () => {
    const b = costBreakdown(cost, [producer]);
    expect(
      b.subtasks.map((s) => [
        s.taskId,
        s.agentId,
        s.agentName,
        s.status,
        s.total,
      ])
    ).toEqual([
      ["child-a", "agent-a", "Producer", "completed", 2.25],
      ["child-b", "agent-b", "Reviewer", "failed", 0],
    ]);
    expect(b.subtasks[0].usage.models).toEqual(["m2"]);
    expect(b.subtasks[1].usage).toEqual({
      models: [],
      calls: 0,
      tokens: 0,
      amount: 0,
    });
  });

  it("keeps the totals the ledger gave", () => {
    const b = costBreakdown(cost, []);
    expect([b.total, b.charged, b.ownKeys]).toEqual([5.05, 4.75, 0.3]);
  });
});

// The panel listed completion and other platform built-ins among what was spent.
describe("spentOnTools", () => {
  const tool = (name: string, amount: number, server: string | null) => ({
    name,
    server,
    connection_id: server ? `c-${server}` : null,
    calls: 1,
    failed: 0,
    amount,
  });
  it("drops free platform built-ins and puts paid tools first", () => {
    expect(
      spentOnTools([
        tool("completion", 0, null),
        tool("search", 0, "github"),
        tool("enrich", 0.2, "apollo"),
        tool("web_fetch", 0.1, null),
      ]).map((t) => t.name)
    ).toEqual(["enrich", "web_fetch", "search"]);
  });
});
