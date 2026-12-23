import { describe, expect, it } from "vitest";
import type { DataplaneResponse } from "@/api/client/types.gen";
import {
  ANY_MACHINE,
  placementPatch,
  placementValue,
  PLATFORM,
  showsMachine,
  toMachineOptions,
} from "./machine";

const machine = (
  id: string,
  revoked: string | null,
  roles = ["mcp"]
): DataplaneResponse => ({
  id,
  name: `box-${id}`,
  backend: "docker",
  connected: true,
  created_at: "2026-12-21T00:00:00Z",
  join_token_id: null,
  last_seen_at: null,
  revoked_at: revoked,
  version: "1",
  roles,
  harnesses: [],
});

describe("machine", () => {
  it("offers only machines that are not revoked", () => {
    expect(
      toMachineOptions([
        machine("a", null),
        machine("b", "2026-12-21T01:00:00Z"),
      ])
    ).toEqual([{ id: "a", name: "box-a" }]);
  });

  it("leaves out a machine that runs no MCP servers", () => {
    expect(
      toMachineOptions([
        machine("a", null, ["harness"]),
        machine("b", null, ["mcp", "harness"]),
      ])
    ).toEqual([{ id: "b", name: "box-b" }]);
  });

  it("shows where a connection runs once it runs on a machine or there is one to choose", () => {
    const none = { status: "ready" as const, machines: [] };
    expect(showsMachine(none, "platform", null)).toBe(false);
    expect(showsMachine(none, "machine", "a")).toBe(true);
    expect(showsMachine(none, "machines", null)).toBe(true);
    expect(showsMachine({ status: "hidden" }, "platform", null)).toBe(false);
    expect(showsMachine({ status: "hidden" }, "machine", "a")).toBe(true);
    expect(
      showsMachine({ status: "error", message: "x" }, "platform", null)
    ).toBe(true);
    expect(
      showsMachine(
        { status: "ready", machines: [{ id: "a", name: "box" }] },
        "platform",
        null
      )
    ).toBe(true);
  });

  it("maps where a connection runs to the picker and back", () => {
    expect(placementValue("platform", null)).toBe(PLATFORM);
    expect(placementValue(undefined, null)).toBe(PLATFORM);
    expect(placementValue("machines", null)).toBe(ANY_MACHINE);
    expect(placementValue("machine", "a")).toBe("a");
    expect(placementPatch(PLATFORM)).toEqual({
      run_on: "platform",
      dataplane_id: null,
    });
    expect(placementPatch(ANY_MACHINE)).toEqual({
      run_on: "machines",
      dataplane_id: null,
    });
    expect(placementPatch("a")).toEqual({
      run_on: "machine",
      dataplane_id: "a",
    });
  });
});
