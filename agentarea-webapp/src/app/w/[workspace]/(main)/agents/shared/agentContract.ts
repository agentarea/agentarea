import type {
  AgentCreateRequest,
  AgentResponse,
  AgentUpdate,
  CodeToolConfig,
  ConnectionToolConfig,
} from "@/api/client/types.gen";
import type {
  AgentFormValues,
  AgentSkill,
  AnswerCheckFormValues,
  CodeToolModelIds,
} from "../create/types";
import { ALL_FILES, FILES_TOOLSET } from "../create/utils/toolFiles";

type AgentTool = NonNullable<AgentResponse["tools"]>[number];

/** A connection entry of the kind the form edits it as; one of no known kind is carried. */
function isConnectionOf(
  kind: NonNullable<ConnectionToolConfig["kind"]>
): (t: AgentTool) => t is ConnectionToolConfig {
  return (t): t is ConnectionToolConfig =>
    t.type === "connection" && t.kind === kind;
}

const isMcpConnection = isConnectionOf("mcp");
const isOpenApiConnection = isConnectionOf("openapi");

function toFormSkill(skill: Record<string, unknown>): AgentSkill {
  const { id, name, description } = skill;
  if (typeof id !== "string" || typeof name !== "string") {
    throw new Error(
      `Agent skill without an id or name: ${JSON.stringify(skill)}`
    );
  }
  return {
    id,
    name,
    description: typeof description === "string" ? description : null,
  };
}

// Only the ids that are set, so toolsets without models carry no model keys.
function toModelIds(source: CodeToolModelIds): CodeToolModelIds {
  return Object.fromEntries(
    (["image_model_id", "video_model_id"] as const).flatMap((key) =>
      source[key] ? [[key, source[key]]] : []
    )
  );
}

/** The inverse of `toToolsPayload`: stored agent or preset tools as form state. */
export function toToolsConfig(
  tools: AgentTool[]
): AgentFormValues["tools_config"] {
  return {
    mcp_server_configs: tools.filter(isMcpConnection).map((t) => ({
      mcp_server_id: t.name,
      allowed_tools:
        t.settings?.allowed_tools?.map((tool) => ({
          tool_name: tool.tool_name,
          requires_user_confirmation: tool.requires_user_confirmation ?? false,
        })) ?? null,
    })),
    openapi_configs: tools.filter(isOpenApiConnection).map((t) => ({
      openapi_connection_id: t.name,
      allowed_tools:
        t.settings?.allowed_tools?.map((tool) => tool.tool_name) ?? null,
      load_mode: t.settings?.load_mode ?? undefined,
      requires_user_confirmation:
        t.settings?.requires_user_confirmation ?? false,
    })),
    builtin_tools: tools
      .filter((t): t is CodeToolConfig => t.type === "code")
      .map((t) => ({
        tool_name: t.name,
        disabled_methods: Object.fromEntries(
          (t.settings?.disabled_methods ?? []).map((method) => [method, false])
        ),
        requires_user_confirmation:
          t.settings?.requires_user_confirmation ?? false,
        ...toModelIds(t.settings ?? {}),
        ...(t.settings?.models ? { models: t.settings.models } : {}),
        ...(t.settings?.files ? { files: t.settings.files } : {}),
      })),
    carried_tools: tools.filter(
      (t) => t.type !== "code" && !isMcpConnection(t) && !isOpenApiConnection(t)
    ),
  };
}

export function toAnswerCheckForm(
  setting: AgentResponse["answer_check"]
): AnswerCheckFormValues {
  return {
    enabled: setting ? (setting.enabled ?? true) : false,
    language: setting?.language ?? "",
    rewrite_instruction: setting?.rewrite_instruction ?? null,
  };
}

/** Null when nothing is set, so an untouched agent keeps no setting at all. */
export function toAnswerCheckPayload(
  form: AnswerCheckFormValues
): NonNullable<AgentUpdate["answer_check"]> | null {
  const language = form.language.trim() || null;
  if (!form.enabled && !language && !form.rewrite_instruction) return null;
  return {
    enabled: form.enabled,
    language,
    rewrite_instruction: form.rewrite_instruction,
  };
}

export function fromAgent(agent: AgentResponse): AgentFormValues {
  return {
    name: agent.name,
    description: agent.description ?? "",
    instruction: agent.instruction ?? "",
    model_id: agent.model_id ?? "",
    client_id: agent.client_id ?? "",
    reasoning_effort: agent.reasoning_effort ?? "",
    tools_config: toToolsConfig(agent.tools ?? []),
    planning: agent.planning ?? false,
    a2ui_enabled: agent.a2ui_enabled ?? false,
    answer_check: toAnswerCheckForm(agent.answer_check),
    skills: (agent.skills ?? []).map(toFormSkill),
  };
}

export function toToolsPayload(
  toolsConfig: AgentFormValues["tools_config"]
): NonNullable<AgentUpdate["tools"]> {
  const tools: NonNullable<AgentUpdate["tools"]> = [];

  for (const mcp of toolsConfig.mcp_server_configs) {
    const allowed =
      mcp.allowed_tools?.map((tool) => ({
        tool_name: tool.tool_name,
        requires_user_confirmation: tool.requires_user_confirmation ?? false,
      })) ?? null;
    tools.push({
      type: "connection",
      name: mcp.mcp_server_id,
      settings: { allowed_tools: allowed },
    });
  }

  for (const openapi of toolsConfig.openapi_configs ?? []) {
    tools.push({
      type: "connection",
      name: openapi.openapi_connection_id,
      settings: {
        allowed_tools:
          openapi.allowed_tools?.map((tool_name) => ({ tool_name })) ?? null,
        load_mode: openapi.load_mode,
        requires_user_confirmation: openapi.requires_user_confirmation ?? null,
      },
    });
  }

  for (const builtin of toolsConfig.builtin_tools ?? []) {
    const disabled = builtin.disabled_methods
      ? Object.entries(builtin.disabled_methods)
          .filter(([, enabled]) => enabled === false)
          .map(([method]) => method)
      : null;
    tools.push({
      type: "code",
      name: builtin.tool_name,
      settings: {
        disabled_methods: disabled?.length ? disabled : null,
        requires_user_confirmation: builtin.requires_user_confirmation ?? null,
        ...toModelIds(builtin),
        ...(builtin.models ? { models: builtin.models } : {}),
        // Said outright: an update that names no files keeps the agent's current ones.
        ...(builtin.tool_name === FILES_TOOLSET
          ? { files: builtin.files ?? ALL_FILES }
          : {}),
      },
    });
  }

  return [...tools, ...(toolsConfig.carried_tools ?? [])];
}

// The update endpoint reads null as "leave unchanged", so every collection is
// sent explicitly, empty included, for a cleared field to reach the agent.
function toAgentBody(input: AgentFormValues) {
  return {
    name: input.name,
    description: input.description,
    instruction: input.instruction,
    model_id: input.client_id ? "" : input.model_id,
    client_id: input.client_id || null,
    // A runner's CLI takes a level, not a token budget.
    ...(input.client_id
      ? {
          reasoning_effort: input.reasoning_effort || null,
          reasoning_max_tokens: null,
        }
      : {}),
    tools: toToolsPayload(input.tools_config),
    planning: input.planning,
    a2ui_enabled: input.a2ui_enabled,
    answer_check: toAnswerCheckPayload(input.answer_check),
    skill_ids: (input.skills ?? []).map((skill) => skill.id),
  };
}

export function toAgentUpdate(input: AgentFormValues): AgentUpdate {
  return toAgentBody(input);
}

export function toAgentCreate(input: AgentFormValues): AgentCreateRequest {
  return { ...toAgentBody(input), triggers: input.triggers ?? [] };
}
