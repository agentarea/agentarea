import type {
  AgentResponse,
  McpServerInstanceResponse,
  McpToolSettings,
  OpenApiConnectionResponse,
} from "@/api/client/types.gen";
import { resolveMcpRef } from "@/lib/mcp/resolveMcpRef";
import type { TaskParameterRef } from "../components/taskParameters";

export type ExecutionResource = {
  id: string;
  name: string;
  inherited: boolean;
  taskRefIds: string[];
  unavailable: boolean;
};

/** A connection of either kind (ADR-0071) the run gets, from the agent or the task. */
export type ExecutionConnection = ExecutionResource & {
  kind: "mcp" | "openapi";
  settings: McpToolSettings | null;
  tools: Array<{ name: string; approval: boolean; unavailable: boolean }>;
  restricted: boolean;
};

type ExecutionResourceInput = {
  agent: AgentResponse | null;
  agents: AgentResponse[];
  availableMcps: McpServerInstanceResponse[];
  /** The workspace's API connections, to resolve the ones the run names. */
  availableOpenApi?: OpenApiConnectionResponse[];
  availableSkills: TaskParameterRef[];
  selectedConnections: TaskParameterRef[];
  selectedSkills: TaskParameterRef[];
};

const TASK_RESOURCE_ID =
  /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/** Resolve configured references before merging so task additions retain agent restrictions. */
export function buildExecutionResources({
  agent,
  agents,
  availableMcps,
  availableOpenApi = [],
  availableSkills,
  selectedConnections,
  selectedSkills,
}: ExecutionResourceInput) {
  const connections = new Map<string, ExecutionConnection>();

  const addConnection = (
    ref: TaskParameterRef,
    inherited: boolean,
    settings: McpToolSettings | null = null,
    // The agent's entry says its kind; a task's reference is resolved.
    declared?: ExecutionConnection["kind"]
  ) => {
    const resolvable = inherited || TASK_RESOURCE_ID.test(ref.id);
    const resolved =
      resolvable && declared !== "openapi"
        ? resolveMcpRef(
            inherited ? ref.id : ref.id.toLowerCase(),
            availableMcps,
            []
          )
        : null;
    const instance = resolved?.status === "instance" ? resolved.instance : null;
    const api =
      resolvable && !instance && declared !== "mcp"
        ? availableOpenApi.find(
            (connection) => connection.id.toLowerCase() === ref.id.toLowerCase()
          )
        : undefined;
    const id = instance?.id ?? api?.id ?? ref.id;
    // A configured tool still naming its connection reaches nothing on its own;
    // selecting that connection for the run binds it, keeping its restriction.
    const named =
      !inherited && instance ? connections.get(instance.name) : undefined;
    if (
      instance &&
      named?.inherited &&
      named.unavailable &&
      !connections.has(id)
    ) {
      connections.delete(instance.name);
      addConnection({ id }, true, named.settings);
    }
    const existing = connections.get(id);
    if (existing) {
      if (!inherited && !existing.taskRefIds.includes(ref.id)) {
        existing.taskRefIds.push(ref.id);
      }
      return;
    }

    const available: Array<{ name: string }> =
      resolved?.status === "instance"
        ? resolved.availableTools
        : (api?.available_tools ?? []);
    const allowed = settings?.allowed_tools ?? null;
    const restricted = allowed !== null;
    const serverApproval = Boolean(settings?.requires_user_confirmation);
    const tools = allowed
      ? allowed.map((permission) => ({
          name: permission.tool_name,
          approval:
            serverApproval || Boolean(permission.requires_user_confirmation),
          unavailable:
            available.length > 0 &&
            !available.some((tool) => tool.name === permission.tool_name),
        }))
      : available.map((tool) => ({
          name: tool.name,
          approval: serverApproval,
          unavailable: false,
        }));

    connections.set(id, {
      id,
      kind: api ? "openapi" : (declared ?? "mcp"),
      name: instance?.name ?? api?.name ?? ref.name ?? ref.id,
      inherited,
      taskRefIds: inherited ? [] : [ref.id],
      unavailable: !instance && !api,
      settings,
      tools,
      restricted,
    });
  };

  for (const tool of agent?.tools ?? []) {
    if (tool.type === "mcp")
      addConnection({ id: tool.name }, true, tool.settings ?? null, "mcp");
    if (tool.type === "openapi") {
      // An API connection's operations are names; as a tool list they read
      // like an MCP server's, with the approval set on the whole connection.
      const allowed = tool.settings?.allowed_tools ?? null;
      addConnection(
        { id: tool.settings?.openapi_connection_id ?? tool.name },
        true,
        {
          requires_user_confirmation:
            tool.settings?.requires_user_confirmation ?? null,
          allowed_tools: allowed?.map((name) => ({ tool_name: name })) ?? null,
        },
        "openapi"
      );
    }
  }
  selectedConnections.forEach((ref) => addConnection(ref, false));

  const inheritedSkills: TaskParameterRef[] = (agent?.skills ?? []).flatMap(
    (skill) =>
      typeof skill.id === "string"
        ? [
            {
              id: skill.id,
              name: typeof skill.name === "string" ? skill.name : null,
            },
          ]
        : []
  );
  const skills = new Map<string, ExecutionResource>();
  const knownSkills = [...availableSkills, ...inheritedSkills];
  const addSkill = (ref: TaskParameterRef, inherited: boolean) => {
    const resolved =
      inherited || TASK_RESOURCE_ID.test(ref.id)
        ? knownSkills.find(
            (skill) => skill.id.toLowerCase() === ref.id.toLowerCase()
          )
        : undefined;
    const id = resolved?.id ?? ref.id;
    const existing = skills.get(id);
    if (existing) {
      if (!inherited && !existing.taskRefIds.includes(ref.id))
        existing.taskRefIds.push(ref.id);
      return;
    }
    skills.set(id, {
      id,
      name: resolved?.name ?? ref.name ?? ref.id,
      inherited,
      taskRefIds: inherited ? [] : [ref.id],
      unavailable: !resolved,
    });
  };
  inheritedSkills.forEach((ref) => addSkill(ref, true));
  selectedSkills.forEach((ref) => addSkill(ref, false));

  const delegatedAgents = (agent?.tools ?? []).flatMap((tool) => {
    if (tool.type !== "agent") return [];
    // A delegate reaches the agent id it was saved with; names are not unique.
    const remote = Boolean(tool.settings?.a2a_url);
    const agentId = tool.settings?.agent_id;
    const target =
      remote || !agentId
        ? undefined
        : agents.find((candidate) => candidate.id === agentId);
    return [
      {
        id: target?.id ?? tool.name,
        name: target?.name ?? tool.name,
        inherited: true,
        taskRefIds: [],
        unavailable: !remote && !target,
        remote,
        approval: Boolean(tool.settings?.requires_user_confirmation),
      },
    ];
  });

  const capabilities = (agent?.tools ?? []).flatMap<{
    id: string;
    name: string;
    approval: boolean;
    disabledMethods: string[];
  }>((tool) =>
    tool.type === "code"
      ? [
          {
            id: `code:${tool.name}`,
            name: tool.name,
            approval: Boolean(tool.settings?.requires_user_confirmation),
            disabledMethods: tool.settings?.disabled_methods ?? [],
          },
        ]
      : []
  );

  return {
    connections: [...connections.values()],
    skills: [...skills.values()],
    delegatedAgents,
    capabilities,
  };
}
