import { describe, expect, it } from "vitest";
import type {
  AgentResponse,
  McpServerInstanceResponse,
  OpenApiConnectionResponse,
} from "@/api/client/types.gen";
import { buildExecutionResources } from "./executionResources";

const agent: AgentResponse = {
  id: "orchestrator-id",
  name: "Operations lead",
  slug: "operations-lead",
  status: "active",
};

const mcp: McpServerInstanceResponse = {
  id: "33333333-3333-4333-8333-333333333333",
  name: "Workspace GitHub",
  description: null,
  created_at: "2026-09-11T00:00:00Z",
  updated_at: "2026-09-11T00:00:00Z",
  server_spec_id: "server-id",
  transport: "url",
  json_spec: {},
  verification: {},
  tools: [{ name: "list_issues" }, { name: "delete_repository" }],
};

const crm = {
  id: "55555555-5555-4555-8555-555555555555",
  name: "CRM",
  base_url: "https://crm.example",
  available_tools: [{ name: "list_contacts" }, { name: "delete_contact" }],
} as OpenApiConnectionResponse;

const base = {
  agent,
  agents: [agent],
  availableMcps: [mcp],
  availableSkills: [
    { id: "44444444-4444-4444-8444-444444444444", name: "Triage" },
  ],
  selectedConnections: [],
  selectedSkills: [],
};

describe("automation execution resources", () => {
  it("marks name-only task selections unavailable even if a workspace name matches", () => {
    const result = buildExecutionResources({
      ...base,
      selectedConnections: [{ id: mcp.name }],
      selectedSkills: [{ id: "Triage" }],
    });
    expect(result.connections[0]).toMatchObject({
      unavailable: true,
      tools: [],
    });
    expect(result.skills[0]).toMatchObject({ unavailable: true });
  });

  it("deduplicates name and UUID MCP references without widening inherited tool scope", () => {
    const settings = {
      allowed_tools: [
        { tool_name: "list_issues", requires_user_confirmation: true },
      ],
    };
    const result = buildExecutionResources({
      ...base,
      agent: {
        ...agent,
        tools: [
          { type: "connection", name: mcp.name, settings, missing: true },
        ],
      },
      selectedConnections: [{ id: mcp.id }, { id: mcp.id }],
    });

    expect(result.connections).toHaveLength(1);
    expect(result.connections[0]).toMatchObject({
      id: mcp.id,
      name: mcp.name,
      inherited: true,
      restricted: true,
      settings,
      taskRefIds: [mcp.id],
      tools: [{ name: "list_issues", approval: true, unavailable: false }],
    });
  });

  it("keeps server approval on every tool and marks removed configured tools unavailable", () => {
    const result = buildExecutionResources({
      ...base,
      agent: {
        ...agent,
        tools: [
          {
            type: "connection",
            name: mcp.id,
            kind: "mcp",
            settings: {
              requires_user_confirmation: true,
              allowed_tools: [
                { tool_name: "list_issues" },
                { tool_name: "removed_tool" },
              ],
            },
          },
        ],
      },
    });
    expect(result.connections[0].tools).toEqual([
      { name: "list_issues", approval: true, unavailable: false },
      { name: "removed_tool", approval: true, unavailable: true },
    ]);
  });

  it("narrows a connection to the task's tools, the agent's own or added", () => {
    const narrowed = (id: string, allowedTools: string[]) => ({
      id,
      allowedTools,
    });
    const result = buildExecutionResources({
      ...base,
      availableOpenApi: [crm],
      agent: {
        ...agent,
        tools: [{ type: "connection", name: mcp.id, kind: "mcp" }],
      },
      selectedConnections: [
        narrowed(mcp.id, ["list_issues"]),
        narrowed(crm.id, ["list_contacts"]),
      ],
    });
    expect(
      result.connections.map(({ restricted, tools }) => ({
        restricted,
        tools: tools.map((tool) => tool.name),
      }))
    ).toEqual([
      { restricted: true, tools: ["list_issues"] },
      { restricted: true, tools: ["list_contacts"] },
    ]);
  });

  it("treats an empty tool selection as no tools, not all tools", () => {
    const result = buildExecutionResources({
      ...base,
      agent: {
        ...agent,
        tools: [
          {
            type: "connection",
            name: mcp.id,
            kind: "mcp",
            settings: { allowed_tools: [] },
          },
          {
            type: "connection",
            name: "CRM",
            kind: "openapi",
            settings: { allowed_tools: [] },
          },
        ],
      },
    });
    expect(result.connections[0]).toMatchObject({
      restricted: true,
      tools: [],
    });
    expect(result.connections[1]).toMatchObject({
      kind: "openapi",
      restricted: true,
      tools: [],
    });
  });

  it("shows an unrestricted task addition with concrete tools and removable task origin", () => {
    const result = buildExecutionResources({
      ...base,
      selectedConnections: [{ id: mcp.id }],
    });
    expect(result.connections[0]).toMatchObject({
      inherited: false,
      restricted: false,
      taskRefIds: [mcp.id],
    });
    expect(result.connections[0].tools.map((tool) => tool.name)).toEqual([
      "list_issues",
      "delete_repository",
    ]);
  });

  it("does not treat an unresolved MCP name as an available connection", () => {
    const result = buildExecutionResources({
      ...base,
      selectedConnections: [{ id: "deleted-id", name: "Deleted MCP" }],
    });
    expect(result.connections[0]).toMatchObject({
      id: "deleted-id",
      name: "Deleted MCP",
      unavailable: true,
      tools: [],
    });
  });

  it("merges selected skill IDs while keeping inherited skills when the catalog is unavailable", () => {
    const result = buildExecutionResources({
      ...base,
      availableSkills: [],
      agent: {
        ...agent,
        skills: [
          { id: "44444444-4444-4444-8444-444444444444", name: "Triage" },
        ],
      },
      selectedSkills: [
        { id: "44444444-4444-4444-8444-444444444444" },
        { id: "missing-skill", name: "Removed skill" },
      ],
    });
    expect(result.skills).toEqual([
      {
        id: "44444444-4444-4444-8444-444444444444",
        name: "Triage",
        inherited: true,
        taskRefIds: ["44444444-4444-4444-8444-444444444444"],
        unavailable: false,
      },
      {
        id: "missing-skill",
        name: "Removed skill",
        inherited: false,
        taskRefIds: ["missing-skill"],
        unavailable: true,
      },
    ]);
  });

  it("resolves delegation by the bound agent id, never by name, and keeps remote bindings distinct", () => {
    const result = buildExecutionResources({
      ...base,
      agents: [
        { ...agent, id: "reviewer-id", name: "Reviewer", slug: "reviewer" },
        { ...agent, id: "impostor-id", name: "Reviewer", slug: "reviewer-2" },
      ],
      agent: {
        ...agent,
        tools: [
          {
            type: "agent",
            name: "Reviewer",
            settings: {
              agent_id: "reviewer-id",
              requires_user_confirmation: true,
            },
          },
          { type: "agent", name: "reviewer" },
          {
            type: "agent",
            name: "Remote reviewer",
            settings: { a2a_url: "https://remote.example/a2a" },
          },
        ],
      },
    });
    expect(result.delegatedAgents).toMatchObject([
      {
        id: "reviewer-id",
        name: "Reviewer",
        unavailable: false,
        remote: false,
        approval: true,
      },
      { id: "reviewer", unavailable: true, remote: false },
      { name: "Remote reviewer", unavailable: false, remote: true },
    ]);
  });

  it("retains built-in method exclusions and OpenAPI operation restrictions", () => {
    const result = buildExecutionResources({
      ...base,
      availableOpenApi: [crm],
      agent: {
        ...agent,
        tools: [
          {
            type: "code",
            name: "file_tools",
            settings: { disabled_methods: ["delete_file"] },
          },
          {
            type: "connection",
            name: crm.id,
            kind: "openapi",
            settings: {
              allowed_tools: [{ tool_name: "list_contacts" }],
              requires_user_confirmation: true,
            },
          },
        ],
      },
    });
    expect(result.capabilities).toMatchObject([
      { name: "file_tools", disabledMethods: ["delete_file"] },
    ]);
    // An API connection is a connection, listed beside the MCP servers.
    expect(result.connections).toMatchObject([
      {
        id: crm.id,
        kind: "openapi",
        name: "CRM",
        inherited: true,
        unavailable: false,
        restricted: true,
        tools: [{ name: "list_contacts", approval: true, unavailable: false }],
      },
    ]);
  });

  it("resolves a task's API connection read from connections", () => {
    const result = buildExecutionResources({
      ...base,
      availableOpenApi: [crm],
      selectedConnections: [{ id: crm.id.toUpperCase() }],
    });
    expect(result.connections).toMatchObject([
      {
        id: crm.id,
        kind: "openapi",
        inherited: false,
        unavailable: false,
        restricted: false,
      },
    ]);
    expect(result.connections[0].tools.map((tool) => tool.name)).toEqual([
      "list_contacts",
      "delete_contact",
    ]);
  });

  it("shows task additions while the orchestrator has not been loaded", () => {
    const result = buildExecutionResources({
      ...base,
      agent: null,
      selectedSkills: [{ id: "44444444-4444-4444-8444-444444444444" }],
    });
    expect(result.delegatedAgents).toEqual([]);
    expect(result.skills).toMatchObject([
      { name: "Triage", inherited: false, unavailable: false },
    ]);
  });
});
