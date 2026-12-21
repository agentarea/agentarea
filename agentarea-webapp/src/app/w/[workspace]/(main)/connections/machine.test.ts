import { describe, expect, it } from "vitest";
import type { DataplaneResponse } from "@/api/client/types.gen";
import { showsMachine, toMachineOptions } from "./machine";

const machine = (id: string, revoked: string | null): DataplaneResponse => ({
  id,
  name: `box-${id}`,
  backend: "docker",
  connected: true,
  created_at: "2026-12-21T00:00:00Z",
  join_token_id: null,
  last_seen_at: null,
  revoked_at: revoked,
  version: "1",
});

describe("machine", () => {
  it("offers only machines that are not revoked", () => {
    expect(
      toMachineOptions([machine("a", null), machine("b", "2026-12-21T01:00:00Z")])
    ).toEqual([{ id: "a", name: "box-a" }]);
  });

  it("shows where a connection runs once it names a machine or there is one to choose", () => {
    const none = { status: "ready" as const, machines: [] };
    expect(showsMachine(none, null)).toBe(false);
    expect(showsMachine(none, "a")).toBe(true);
    expect(showsMachine({ status: "hidden" }, null)).toBe(false);
    expect(showsMachine({ status: "hidden" }, "a")).toBe(true);
    expect(showsMachine({ status: "error", message: "x" }, null)).toBe(true);
    expect(
      showsMachine({ status: "ready", machines: [{ id: "a", name: "box" }] }, null)
    ).toBe(true);
  });
});
