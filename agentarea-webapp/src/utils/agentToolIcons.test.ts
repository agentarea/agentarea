import { describe, expect, it } from "vitest";
import type { Agent } from "@/types/agent";
import { resolveAgentToolIcons } from "./agentToolIcons";

const agentWith = (tools: NonNullable<Agent["tools"]>): Agent =>
  ({ id: "a1", name: "Agent", status: "active", tools }) as Agent;

describe("resolveAgentToolIcons", () => {
  it("labels a builtin toolset with its display name, not its namespace", () => {
    const [icon] = resolveAgentToolIcons(
      agentWith([{ type: "code", name: "agentarea/shell" }])
    );

    expect(icon).toEqual({
      kind: "builtin",
      toolName: "agentarea/shell",
      label: "Shell",
    });
  });

  it("keeps the raw name for a toolset the UI does not know", () => {
    const [icon] = resolveAgentToolIcons(
      agentWith([{ type: "code", name: "vendor/unknown" }])
    );

    expect(icon).toEqual({
      kind: "builtin",
      toolName: "vendor/unknown",
      label: "vendor/unknown",
    });
  });

  it("resolves an API connection entry to its connection by id", () => {
    const [icon] = resolveAgentToolIcons(
      agentWith([{ type: "connection", name: "c1", kind: "openapi" }]),
      {
        openApiConnections: [
          {
            id: "c1",
            name: "Yandex Metrica — Read Only",
            base_url: "https://api-metrika.yandex.net",
            icon_url: "https://cdn.test/metrica.png",
          },
        ],
      }
    );

    expect(icon).toEqual({
      kind: "openapi",
      label: "Yandex Metrica — Read Only",
      identity: {
        kind: "client",
        sources: [
          "https://cdn.test/metrica.png",
          "https://api-metrika.yandex.net/favicon.ico",
        ],
        initials: "YA",
      },
      resolved: true,
    });
  });

  it("marks a connection entry the workspace does not see unresolved", () => {
    const [icon] = resolveAgentToolIcons(
      agentWith([{ type: "connection", name: "gone", missing: true }]),
      { openApiConnections: [] }
    );

    expect(icon).toEqual({
      kind: "connection",
      label: "gone",
      resolved: false,
    });
  });

  it("renders a delegated agent as its own kind rather than dropping it", () => {
    const [icon] = resolveAgentToolIcons(
      agentWith([{ type: "agent", name: "BizDev — Score" }])
    );

    expect(icon).toEqual({ kind: "agent", label: "BizDev — Score" });
  });

  it("marks an MCP server entry that matches no instance or server as unresolved", () => {
    const [icon] = resolveAgentToolIcons(
      agentWith([{ type: "connection", name: "dangling-ref", kind: "mcp" }])
    );

    expect(icon).toEqual({
      kind: "mcp",
      identity: undefined,
      label: "dangling-ref",
      resolved: false,
    });
  });
});
