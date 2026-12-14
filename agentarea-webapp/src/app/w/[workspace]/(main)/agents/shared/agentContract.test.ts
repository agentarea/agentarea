import { describe, expect, it } from "vitest";
import type { AgentResponse } from "@/api/client/types.gen";
import {
  fromAgent,
  toAgentCreate,
  toAgentUpdate,
  toToolsPayload,
} from "./agentContract";

describe("toToolsPayload", () => {
  it("keeps null (all tools) distinct from an empty selection (no tools)", () => {
    const tools = toToolsPayload({
      mcp_server_configs: [
        { mcp_server_id: "github-all", allowed_tools: null },
        { mcp_server_id: "github-none", allowed_tools: [] },
        {
          mcp_server_id: "github-some",
          allowed_tools: [{ tool_name: "list_issues" }],
        },
      ],
      openapi_configs: [
        { openapi_connection_id: "crm-all", allowed_tools: null },
        { openapi_connection_id: "crm-none", allowed_tools: [] },
      ],
    });

    expect(tools).toMatchObject([
      { type: "connection", settings: { allowed_tools: null } },
      { type: "connection", settings: { allowed_tools: [] } },
      {
        type: "connection",
        settings: {
          allowed_tools: [
            { tool_name: "list_issues", requires_user_confirmation: false },
          ],
        },
      },
      { type: "connection", settings: { allowed_tools: null } },
      { type: "connection", settings: { allowed_tools: [] } },
    ]);
  });

  it("sends [] for an agent with no tools, never null", () => {
    expect(toToolsPayload({ mcp_server_configs: [] })).toEqual([]);
    expect(
      toToolsPayload({
        mcp_server_configs: [],
        builtin_tools: [],
        openapi_configs: [],
      })
    ).toEqual([]);
  });
});

describe("toAgentCreate", () => {
  it("always sends tools and triggers as arrays", () => {
    const body = toAgentCreate({
      name: "Support desk",
      description: "",
      instruction: "",
      model_id: "",
      client_id: "",
      tools_config: { mcp_server_configs: [] },
      planning: false,
      a2ui_enabled: false,
      answer_check: { enabled: false, language: "", rewrite_instruction: null },
    });

    expect(body.tools).toEqual([]);
    expect(body.answer_check).toBeNull();
    expect(body.triggers).toEqual([]);
    expect(body).not.toHaveProperty("events_config");
  });
});

describe("reasoning level", () => {
  const form = {
    name: "Coder",
    description: "",
    instruction: "",
    model_id: "",
    tools_config: { mcp_server_configs: [] },
    planning: false,
    a2ui_enabled: false,
    answer_check: { enabled: false, language: "", rewrite_instruction: null },
  };

  it("sends a runner agent's level, the model's default as null", () => {
    expect(
      toAgentUpdate({ ...form, client_id: "c1", reasoning_effort: "high" })
    ).toMatchObject({ reasoning_effort: "high", reasoning_max_tokens: null });
    expect(
      toAgentUpdate({ ...form, client_id: "c1", reasoning_effort: "" })
    ).toMatchObject({ reasoning_effort: null });
  });

  it("leaves a platform agent's reasoning untouched", () => {
    const body = toAgentUpdate({
      ...form,
      client_id: "",
      reasoning_effort: "high",
    });
    expect(body).not.toHaveProperty("reasoning_effort");
    expect(body).not.toHaveProperty("reasoning_max_tokens");
  });
});

const delegation = {
  type: "agent" as const,
  name: "bizdev-research",
  settings: {
    description_override: "Researches the lead before BizDev replies",
    requires_user_confirmation: true,
  },
};

const tools: NonNullable<AgentResponse["tools"]> = [
  {
    type: "connection",
    name: "agentarea-github",
    kind: "mcp",
    settings: {
      allowed_tools: [
        { tool_name: "list_issues", requires_user_confirmation: false },
        { tool_name: "create_issue", requires_user_confirmation: true },
      ],
    },
  },
  {
    type: "connection",
    name: "crm-connection-id",
    kind: "openapi",
    settings: {
      allowed_tools: [{ tool_name: "createLead" }],
      load_mode: "searchable",
      requires_user_confirmation: true,
    },
  },
  {
    type: "code",
    name: "agentarea/shell",
    settings: {
      disabled_methods: ["write_file"],
      requires_user_confirmation: true,
    },
  },
  {
    type: "code",
    name: "agentarea/media",
    settings: {
      disabled_methods: null,
      requires_user_confirmation: false,
      image_model_id: "0b6f1c7e-8a4d-4f6e-9d3a-6c1f2e4b5a01",
    },
  },
  delegation,
];

const agent: AgentResponse = {
  id: "7d0c7a52-6a55-4c4c-9a55-2f3f9c1d0b11",
  slug: "bizdev-review",
  name: "BizDev — Review",
  status: "active",
  description: "Reviews inbound leads for agentarea.dev",
  instruction: "Score each lead and draft a reply.",
  model_id: "3b8f1f4e-5f55-4a51-8f53-0a4b8f2f7c21",
  planning: true,
  a2ui_enabled: true,
  skills: [
    { id: "skill-lead-scoring", name: "Lead scoring", description: null },
    {
      id: "skill-reply-drafts",
      name: "Reply drafts",
      description: "Tone guide",
    },
  ],
  tools,
};

describe("fromAgent -> toAgentUpdate", () => {
  it("round-trips every tool, load_mode, skill and a2ui_enabled", () => {
    const update = toAgentUpdate(fromAgent(agent));

    // A connection's kind is the response's to give; the update names it only.
    const sent = tools.map((tool) =>
      tool.type === "connection" ? { ...tool, kind: undefined } : tool
    );
    expect(update.tools).toHaveLength(tools.length);
    expect(update.tools).toEqual(expect.arrayContaining(sent));
    expect(update.skill_ids).toEqual([
      "skill-lead-scoring",
      "skill-reply-drafts",
    ]);
    expect(update.a2ui_enabled).toBe(true);
    expect(update.planning).toBe(true);
    expect(update.name).toBe("BizDev — Review");
  });

  it("drops a removed skill and keeps the delegation tools", () => {
    const values = fromAgent(agent);
    values.skills = (values.skills ?? []).filter(
      (s) => s.id !== "skill-reply-drafts"
    );

    const update = toAgentUpdate(values);

    expect(update.skill_ids).toEqual(["skill-lead-scoring"]);
    expect(update.tools).toContainEqual(delegation);
  });

  it("sends explicit empties so a cleared form clears the agent", () => {
    const values = fromAgent(agent);
    values.skills = [];
    values.tools_config = {
      ...values.tools_config,
      mcp_server_configs: [],
      openapi_configs: [],
      builtin_tools: [],
    };

    const update = toAgentUpdate(values);

    expect(update.skill_ids).toEqual([]);
    expect(update.tools).toEqual([delegation]);
  });
});

describe("answer check", () => {
  it("keeps the instruction the form does not edit and turns the check off", () => {
    const values = fromAgent({
      ...agent,
      answer_check: {
        enabled: true,
        language: "ru",
        rewrite_instruction: "Свой промпт",
      },
    });
    expect(values.answer_check).toEqual({
      enabled: true,
      language: "ru",
      rewrite_instruction: "Свой промпт",
    });

    values.answer_check.enabled = false;
    expect(toAgentUpdate(values).answer_check).toEqual({
      enabled: false,
      language: "ru",
      rewrite_instruction: "Свой промпт",
    });
  });

  it("sends nothing for an agent that never set it", () => {
    expect(toAgentUpdate(fromAgent(agent)).answer_check).toBeNull();
  });

  it("an enabled check with no language sends a null language", () => {
    const values = fromAgent(agent);
    values.answer_check = {
      enabled: true,
      language: "  ",
      rewrite_instruction: null,
    };
    expect(toAgentUpdate(values).answer_check).toEqual({
      enabled: true,
      language: null,
      rewrite_instruction: null,
    });
  });
});
