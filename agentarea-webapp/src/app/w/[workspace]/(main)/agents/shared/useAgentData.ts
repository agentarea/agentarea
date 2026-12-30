import type {
  ApiKeyResponse,
  SecretResponse,
  TaskDefinitionResponse,
} from "@/api/client/types.gen";
import {
  getAgent,
  listAgents,
  listAllTools,
  listAPIKeys,
  listConnectionsToolPolicies,
  listMCPServerInstances,
  listMCPServers,
  listModelInstances,
  listSecrets,
  listTaskDefinitions,
} from "@/lib/api";
import type {
  Agent,
  MCPServer,
  MCPServerInstance,
  ModelInstance,
} from "@/lib/api";
import type { AgentFormValues } from "../create/types";
import type { Toolset } from "../create/utils/toolPacks";
import { fromAgent } from "./agentContract";
import {
  workspaceToolVerdicts,
  type WorkspaceToolVerdicts,
} from "./workspaceToolPolicy";

export interface AgentData {
  mcpServers: MCPServer[];
  llmModelInstances: ModelInstance[];
  mcpInstanceList: MCPServerInstance[];
  /** The MCP connections could not be listed; the list is empty for that, not for want of any. */
  mcpInstancesFailed: boolean;
  builtinTools: Toolset[];
  /** What the workspace denies or holds for approval, whatever the agent sets. */
  toolVerdicts: WorkspaceToolVerdicts;
}

export interface AgentEditData extends AgentData {
  agent: Agent;
  initialData: AgentFormValues;
}

export async function loadAgentData(): Promise<AgentData> {
  // Fetch MCP servers
  const response = await listMCPServers({ page_size: 100 });
  const rawServers = response.data?.items ?? [];
  const mcpServers: MCPServer[] = rawServers.map((server: MCPServer) => {
    const withDownloads = server as MCPServer & { downloads?: number };
    return {
      ...server,
      status: ["published", "draft", "pending", "rejected"].includes(
        server.status
      )
        ? (server.status as MCPServer["status"])
        : "draft",
      ...(typeof withDownloads.downloads === "number"
        ? { downloads: withDownloads.downloads }
        : {}),
    };
  });

  // Fetch LLM model instances
  const llmResponse = await listModelInstances({ kind: "chat" });
  const llmModelInstances = llmResponse.data || [];

  // Fetch MCP server instances
  const mcpInstancesResponse = await listMCPServerInstances();
  const mcpInstanceList = mcpInstancesResponse.data || [];
  if (mcpInstancesResponse.error) {
    console.error(
      "Failed to load MCP connections:",
      mcpInstancesResponse.error
    );
  }

  // Fetch code tools (previously called builtin tools)
  const codeToolsResponse = await listAllTools({ include: "code" });
  const builtinTools = codeToolsResponse.data || [];
  if (codeToolsResponse.error) {
    console.error("Failed to load platform tools:", codeToolsResponse.error);
  }

  // Without them the editor shows no workspace verdicts; the runtime still applies them.
  const toolPolicies = await listConnectionsToolPolicies();
  if (toolPolicies.error) {
    console.error(
      "Failed to load workspace tool policies:",
      toolPolicies.error
    );
  }

  return {
    mcpServers,
    llmModelInstances,
    mcpInstanceList,
    mcpInstancesFailed: Boolean(mcpInstancesResponse.error),
    builtinTools,
    toolVerdicts: toolPolicies.data
      ? workspaceToolVerdicts(toolPolicies.data)
      : {},
  };
}

export async function loadAgentEditData(
  agentId: string
): Promise<AgentEditData> {
  // Load base data
  const baseData = await loadAgentData();

  // Fetch agent data
  const agentResponse = await getAgent(agentId);
  const agent: Agent | undefined = agentResponse.data;

  if (!agent) {
    throw new Error("Agent not found");
  }

  return {
    ...baseData,
    agent,
    initialData: fromAgent(agent),
  };
}

/** What the delegation picker offers; a list is null when it failed to load. */
export interface DelegationData {
  agents: Agent[] | null;
  secrets: SecretResponse[] | null;
  tasks: TaskDefinitionResponse[] | null;
}

export async function loadDelegationData(): Promise<DelegationData> {
  const [agents, secrets, tasks] = await Promise.all([
    listAgents(),
    listSecrets(),
    // The API's ceiling.
    listTaskDefinitions({ limit: 1000 }),
  ]);
  if (agents.error) {
    console.error("Failed to load agents for delegation:", agents.error);
  }
  if (secrets.error) {
    console.error("Failed to load secrets for delegation:", secrets.error);
  }
  if (tasks.error) {
    console.error("Failed to load saved tasks for the agent:", tasks.error);
  }
  return {
    tasks: tasks.error ? null : (tasks.data ?? []),
    agents: agents.error ? null : (agents.data ?? []),
    secrets: secrets.error ? null : (secrets.data ?? []),
  };
}

/** The keys that reach this one agent over A2A; null when they failed to load. */
export async function loadAgentKeys(
  agentId: string
): Promise<ApiKeyResponse[] | null> {
  const result = await listAPIKeys(agentId);
  if (result.error) {
    console.error("Failed to load the agent's keys:", result.error);
    return null;
  }
  return result.data ?? [];
}
