import type {
  AgentUpdate,
  CodeToolSettings,
  TriggerSpec,
} from "@/api/client/types.gen";

/**
 * MCP Tool configuration type
 */
export type MCPToolConfig = {
  tool_name: string;
  requires_user_confirmation?: boolean;
};

/**
 * MCP Server configuration type
 */
export type MCPServerConfig = {
  mcp_server_id: string;
  // null = every tool of the server, including ones it adds later; [] = none
  allowed_tools: MCPToolConfig[] | null;
};

/**
 * OpenAPI Connection configuration type
 */
export type OpenAPIConfig = {
  openapi_connection_id: string;
  openapi_connection_name?: string; // resolved name for backend; filled by picker
  allowed_tools: string[] | null; // operation names; null = all, including ones added later; [] = none
  // Set through the API only; "searchable" keeps the operations out of the model's tool
  // list whatever they weigh. Without it the platform decides by their size.
  load_mode?: "explicit" | "searchable";
  requires_user_confirmation?: boolean;
};

/**
 * Builtin Tool configuration type
 */
export type BuiltinToolConfig = {
  tool_name: string;
  requires_user_confirmation?: boolean;
  enabled?: boolean;
  disabled_methods?: { [methodName: string]: boolean };
  /** The models agentarea/llm may call; the form carries them unedited. */
  models?: CodeToolSettings["models"];
  /** The workspace files agentarea/context reaches; absent is every one. */
  files?: CodeToolSettings["files"];
} & CodeToolModelIds;

/**
 * Model instances a code toolset runs on (agentarea/media)
 */
export type CodeToolModelIds = Pick<
  CodeToolSettings,
  "image_model_id" | "video_model_id"
>;

/**
 * Agent skill reference for form state
 */
export type AgentSkill = {
  id: string;
  name: string;
  description?: string | null;
};

/** The agent's answer check as the form edits it; `rewrite_instruction` is carried. */
export type AnswerCheckFormValues = {
  enabled: boolean;
  language: string;
  rewrite_instruction: string | null;
};

/**
 * Main form values for agent creation
 * Extends the API's AgentCreate type with our custom instruction field
 */
export type AgentFormValues = {
  name: string;
  description: string;
  instruction: string;
  model_id: string;
  // A Codex or Claude Code client whose runner runs the agent, or "" for the platform's own loop.
  client_id: string;
  // The level a runner agent's CLI reasons at, or "" for the model's default.
  reasoning_effort?: string;
  tools_config: {
    mcp_server_configs: MCPServerConfig[];
    builtin_tools?: BuiltinToolConfig[];
    openapi_configs?: OpenAPIConfig[];
    // Tools this form does not edit (e.g. delegation), sent back unchanged.
    carried_tools?: NonNullable<AgentUpdate["tools"]>;
  };
  planning: boolean;
  a2ui_enabled: boolean;
  answer_check: AnswerCheckFormValues;
  skills?: AgentSkill[];
  // Created together with the agent; an existing agent's triggers live on /triggers
  triggers?: TriggerSpec[];
};
