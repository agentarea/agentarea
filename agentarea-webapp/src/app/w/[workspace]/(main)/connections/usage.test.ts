import { describe, expect, it } from "vitest";
import type { AgentResponse } from "@/api/client/types.gen";
import {
  buildConnectionUsage,
  readLastDispatch,
  type ConnectionKey,
} from "./usage";

function agent(
  name: string,
  tools: AgentResponse["tools"]
): AgentResponse {
  return {
    id: `id-${name}`,
    name,
    slug: name,
    status: "active",
    tools,
  } as AgentResponse;
}

const connections = [
  { id: "11111111-1111-1111-1111-111111111111", name: "github", kind: "mcp" },
  { id: "22222222-2222-2222-2222-222222222222", name: "stripe", kind: "mcp" },
] as const satisfies ConnectionKey[];

describe("buildConnectionUsage", () => {
  it("matches a connection referenced by name as well as by id", () => {
    const usage = buildConnectionUsage(
      [
        agent("by-id", [
          {
            type: "mcp",
            name: "11111111-1111-1111-1111-111111111111",
            settings: { allowed_tools: [{ tool_name: "create_issue" }] },
          },
        ]),
        agent("by-name", [
          {
            type: "mcp",
            name: "github",
            settings: { allowed_tools: [{ tool_name: "list_issues" }] },
          },
        ]),
      ],
      connections
    );

    expect(usage["11111111-1111-1111-1111-111111111111"]).toEqual({
      agents: 2,
      grantedTools: 2,
      folders: [],
    });
  });

  it("counts distinct granted tools, not grants", () => {
    const usage = buildConnectionUsage(
      [
        agent("a", [
          {
            type: "mcp",
            name: "github",
            settings: {
              allowed_tools: [
                { tool_name: "create_issue" },
                { tool_name: "list_issues" },
              ],
            },
          },
        ]),
        agent("b", [
          {
            type: "mcp",
            name: "github",
            settings: { allowed_tools: [{ tool_name: "create_issue" }] },
          },
        ]),
      ],
      connections
    );

    expect(usage["11111111-1111-1111-1111-111111111111"].grantedTools).toBe(2);
  });

  it("reports an unrestricted grant as null instead of a number", () => {
    const usage = buildConnectionUsage(
      [agent("wildcard", [{ type: "mcp", name: "github", settings: null }])],
      connections
    );

    expect(usage["11111111-1111-1111-1111-111111111111"]).toEqual({
      agents: 1,
      grantedTools: null,
      folders: [],
    });
  });

  it("leaves untouched connections at zero", () => {
    const usage = buildConnectionUsage(
      [agent("a", [{ type: "mcp", name: "github", settings: null }])],
      connections
    );

    expect(usage["22222222-2222-2222-2222-222222222222"]).toEqual({
      agents: 0,
      grantedTools: 0,
      folders: [],
    });
  });

  it("ignores non-MCP tool configs that share a connection name", () => {
    const usage = buildConnectionUsage(
      [
        agent("coder", [
          { type: "code", name: "github" } as NonNullable<
            AgentResponse["tools"]
          >[number],
        ]),
      ],
      connections
    );

    expect(usage["11111111-1111-1111-1111-111111111111"].agents).toBe(0);
  });
});

describe("readLastDispatch", () => {
  it("reads the dispatch record written on every tool call", () => {
    expect(
      readLastDispatch({
        schema_version: 1,
        status: "failed",
        at: "2026-09-21T10:00:00Z",
        error: "connection refused",
      })
    ).toEqual({
      status: "failed",
      at: "2026-09-21T10:00:00Z",
      error: "connection refused",
    });
  });

  it("treats a missing record as never called", () => {
    expect(readLastDispatch(null)).toBeNull();
    expect(readLastDispatch({})).toBeNull();
  });

  it("unwraps a structured error object", () => {
    expect(
      readLastDispatch({ status: "failed", at: null, error: { message: "boom" } })
    ).toEqual({ status: "failed", at: null, error: "boom" });
  });
});

describe("connection folders", () => {
  it("names the folders a connection is linked into", () => {
    const usage = buildConnectionUsage([], connections, [
      { name: "CTRM-BA", connections: [{ id: connections[0].id }] },
      { name: "Sales", connections: [{ id: connections[0].id }] },
      { name: "Empty", connections: [] },
    ]);

    expect(usage[connections[0].id].folders).toEqual(["CTRM-BA", "Sales"]);
    expect(usage[connections[1].id].folders).toEqual([]);
  });

  it("counts an API connection's agents and folders under its own kind", () => {
    const api: ConnectionKey = {
      id: "33333333-3333-3333-3333-333333333333",
      name: "github",
      kind: "openapi",
    };
    const usage = buildConnectionUsage(
      [
        agent("api", [{ type: "openapi", name: "github", settings: null }]),
        agent("mcp", [{ type: "mcp", name: "github", settings: null }]),
      ],
      [...connections, api],
      [{ name: "Ops", connections: [{ id: api.id }] }]
    );

    expect(usage[api.id]).toEqual({
      agents: 1,
      grantedTools: null,
      folders: ["Ops"],
    });
    expect(usage[connections[0].id].agents).toBe(1);
  });

  it("counts a connection entry against a connection of either kind by id", () => {
    const api: ConnectionKey = {
      id: "33333333-3333-3333-3333-333333333333",
      name: "crm",
      kind: "openapi",
    };
    const usage = buildConnectionUsage(
      [
        agent("both", [
          { type: "connection", name: api.id, settings: null },
          {
            type: "connection",
            name: connections[1].id,
            settings: { allowed_tools: [{ tool_name: "refund" }] },
          },
        ]),
        agent("by-name", [{ type: "connection", name: "crm", settings: null }]),
      ],
      [...connections, api]
    );

    expect(usage[api.id]).toMatchObject({ agents: 1, grantedTools: null });
    expect(usage[connections[1].id]).toMatchObject({
      agents: 1,
      grantedTools: 1,
    });
  });
});
