import { describe, expect, it } from "vitest";
import {
  composeTaskParameters,
  normalizeTaskParameters,
} from "./taskParameters";

describe("trigger task parameters", () => {
  it("reads a run's connections from connections or the MCP-era names, and writes connections", () => {
    for (const key of ["connections", "mcps", "mcp", "mcp_servers"]) {
      const parsed = normalizeTaskParameters({ [key]: [{ id: "c1" }] });
      expect(parsed.connections).toEqual([
        { id: "c1", name: null, description: null },
      ]);
      expect(parsed.rest).toEqual({});
      expect(composeTaskParameters(parsed)).toEqual({
        connections: [{ id: "c1" }],
      });
    }
  });

  it("keeps the tools a connection is narrowed to", () => {
    const connections = [{ id: "c1", allowed_tools: ["list"] }, { id: "c2" }];
    expect(
      composeTaskParameters(normalizeTaskParameters({ connections }))
    ).toEqual({ connections });
  });

  it("prefers connections over an older name", () => {
    const parsed = normalizeTaskParameters({
      connections: [{ id: "new" }],
      mcps: [{ id: "old" }],
    });
    expect(parsed.connections.map((ref) => ref.id)).toEqual(["new"]);
  });
});
