import { describe, expect, it } from "vitest";
import { delegationsOf } from "./delegation";
import { reduceState } from "./reducer";

const start = {
  eventType: "delegation.started",
  data: {
    tool_call_id: "call-1",
    tool_name: "delegate_to_channel_producer",
    target_agent_id: "agent-2",
    target_agent_name: "channel-producer",
    message: "Make episode 1",
    reserved_budget: "49.97",
  },
};

describe("delegationsOf", () => {
  it("keeps the hand-off's message and reserve once the subtask fails", () => {
    const state = reduceState([
      start,
      {
        eventType: "delegation.failed",
        data: {
          tool_call_id: "call-1",
          target_agent_name: "channel-producer",
          child_task_id: "child-1",
          child_cost: 0.71,
          reserved_budget: "49.97",
          error: "Activity task failed",
        },
      },
    ]);
    expect(delegationsOf(state.parts)).toEqual([
      {
        agentId: "agent-2",
        agentName: "channel-producer",
        message: "Make episode 1",
        childTaskId: "child-1",
        status: "failed",
        reserved: 49.97,
        spent: 0.71,
        error: "Activity task failed",
        remote: false,
      },
    ]);
  });

  it("reads a running subtask, and one that ended before spend was reported", () => {
    const running = delegationsOf(reduceState([start]).parts)[0];
    expect(running.status).toBe("running");
    expect(running.spent).toBeNull();

    const older = delegationsOf(
      reduceState([
        { ...start, data: { ...start.data, reserved_budget: undefined } },
        {
          eventType: "delegation.failed",
          data: { tool_call_id: "call-1", cancelled: true },
        },
      ]).parts
    )[0];
    expect(older).toMatchObject({
      status: "cancelled",
      reserved: null,
      spent: null,
    });
  });

  it("reads a completed subtask that reported a failure as failed", () => {
    const [d] = delegationsOf(
      reduceState([
        start,
        {
          eventType: "delegation.completed",
          data: { tool_call_id: "call-1", success: false, child_cost: 0.2 },
        },
      ]).parts
    );
    expect(d.status).toBe("failed");
  });
});
