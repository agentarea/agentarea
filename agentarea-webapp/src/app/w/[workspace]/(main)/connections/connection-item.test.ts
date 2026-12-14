import { describe, expect, it } from "vitest";
import type { ConnectionResponse } from "@/api/client/types.gen";
import {
  mcpInstanceOf,
  openApiConnectionOf,
  readMcpInstance,
  splitByKind,
  verificationStatusOf,
} from "./connection-item";

function connection(
  id: string,
  kind: ConnectionResponse["kind"],
  record: Record<string, unknown>
): ConnectionResponse {
  return {
    id,
    kind,
    name: `conn-${id.slice(0, 4)}`,
    description: null,
    auth_config_id: null,
    managed_by: null,
    cost: null,
    last_dispatch: null,
    personal: false,
    is_owner: true,
    account: null,
    can_edit: true,
    can_manage: true,
    created_at: "2026-12-01T10:00:00Z",
    updated_at: "2026-12-01T10:00:00.123456Z",
    mcp: kind === "mcp" ? record : null,
    openapi: kind === "openapi" ? record : null,
  };
}

const api = connection("11111111-1111-4111-8111-111111111111", "openapi", {
  base_url: "https://api.example.com",
  status: "active",
  available_tools: [
    { name: "list_orders", description: "List", inputSchema: null },
    {
      name: "get_order",
      description: "Get",
      inputSchema: { type: "object", required: ["id"] },
    },
  ],
});

const mcp = connection("22222222-2222-4222-8222-222222222222", "mcp", {
  server_spec_id: "spec",
  transport: "url",
  json_spec: {},
  verification: { status: "verified" },
});

describe("connection records", () => {
  it("reads a stored tool without a schema as one taking no arguments", () => {
    const tools = openApiConnectionOf(api).available_tools;

    expect(tools[0].inputSchema).toEqual({ type: "object", properties: {} });
    expect(tools[1].inputSchema).toEqual({ type: "object", required: ["id"] });
  });

  it("throws for the wrong kind: that is a bug, never a guess", () => {
    expect(() => mcpInstanceOf(api)).toThrow();
    expect(() => openApiConnectionOf(mcp)).toThrow();
  });

  it("names a record that does not fit instead of failing the list", () => {
    const broken = connection("33333333-3333-4333-8333-333333333333", "mcp", {
      transport: "url",
    });

    const split = splitByKind([mcp, broken, api]);

    expect(split.instances.map((i) => i.id)).toEqual([mcp.id]);
    expect(split.openApiConnections.map((c) => c.id)).toEqual([api.id]);
    expect(split.unreadable).toEqual([broken.name]);
    expect(readMcpInstance(broken)).toBeNull();
  });

  it("reads the verification status without parsing the record", () => {
    expect(verificationStatusOf(mcp)).toBe("verified");
    expect(verificationStatusOf(api)).toBeNull();
  });
});
