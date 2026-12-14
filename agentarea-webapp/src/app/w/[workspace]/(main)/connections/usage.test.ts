import { describe, expect, it } from "vitest";
import type { AgentResponse } from "@/api/client/types.gen";
import {
  buildConnectionUsage,
  readLastDispatch,
  type ConnectionKey,
} from "./usage";

function agent(name: string, tools: AgentResponse["tools"]): AgentResponse {
  return {
    id: `id-${name}`,
    name,
    slug: name,
    status: "active",
    tools,
  } as AgentResponse;
}

const GITHUB = "11111111-1111-1111-1111-111111111111";
const STRIPE = "22222222-2222-2222-2222-222222222222";
const connections = [{ id: GITHUB }, { id: STRIPE }] satisfies ConnectionKey[];

describe("buildConnectionUsage", () => {
  it("counts the agents whose connection entry names it", () => {
    const usage = buildConnectionUsage(
      [
        agent("a", [
          {
            type: "connection",
            name: GITHUB,
            settings: { allowed_tools: [{ tool_name: "create_issue" }] },
          },
        ]),
        agent("b", [
          {
            type: "connection",
            name: GITHUB,
            settings: { allowed_tools: [{ tool_name: "list_issues" }] },
          },
        ]),
      ],
      connections
    );

    expect(usage[GITHUB]).toEqual({ agents: 2, grantedTools: 2, folders: [] });
  });

  it("counts distinct granted tools, not grants", () => {
    const usage = buildConnectionUsage(
      [
        agent("a", [
          {
            type: "connection",
            name: GITHUB,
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
            type: "connection",
            name: GITHUB,
            settings: { allowed_tools: [{ tool_name: "create_issue" }] },
          },
        ]),
      ],
      connections
    );

    expect(usage[GITHUB].grantedTools).toBe(2);
  });

  it("reports an unrestricted grant as null instead of a number", () => {
    const usage = buildConnectionUsage(
      [
        agent("wildcard", [
          { type: "connection", name: GITHUB, settings: null },
        ]),
      ],
      connections
    );

    expect(usage[GITHUB]).toEqual({
      agents: 1,
      grantedTools: null,
      folders: [],
    });
  });

  it("leaves untouched connections at zero", () => {
    const usage = buildConnectionUsage(
      [agent("a", [{ type: "connection", name: GITHUB, settings: null }])],
      connections
    );

    expect(usage[STRIPE]).toEqual({ agents: 0, grantedTools: 0, folders: [] });
  });

  it("ignores an entry that names no connection by id, and other tool types", () => {
    const usage = buildConnectionUsage(
      [
        agent("by-name", [
          { type: "connection", name: "github", settings: null },
        ]),
        agent("coder", [{ type: "code", name: GITHUB }]),
      ],
      connections
    );

    expect(usage[GITHUB].agents).toBe(0);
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
      readLastDispatch({
        status: "failed",
        at: null,
        error: { message: "boom" },
      })
    ).toEqual({ status: "failed", at: null, error: "boom" });
  });
});

describe("connection folders", () => {
  it("names the folders a connection is linked into", () => {
    const usage = buildConnectionUsage([], connections, [
      { name: "CTRM-BA", connections: [{ id: GITHUB }] },
      { name: "Sales", connections: [{ id: GITHUB }] },
      { name: "Empty", connections: [] },
    ]);

    expect(usage[GITHUB].folders).toEqual(["CTRM-BA", "Sales"]);
    expect(usage[STRIPE].folders).toEqual([]);
  });
});
