import { getTranslations } from "next-intl/server";
import CatalogSuggestions from "@/components/CatalogSuggestions";
import EmptyState from "@/components/EmptyState";
import RetryEmptyState from "@/components/EmptyState/RetryEmptyState";
import FormError from "@/components/FormError";
import AgentsScene from "@/components/illustrations/AgentsScene";
import {
  getAllTasks,
  listAgents,
  listMCPServerInstances,
  listMCPServers,
  listModelInstances,
  listOpenAPIConnections,
  listTriggers,
} from "@/lib/api";
import { apiErrorMessage } from "@/lib/api-errors";
import { McpInstance, McpServer } from "@/lib/mcp/resolveMcpRef";
import {
  resolveAgentToolIcons,
  type OpenApiConnectionRef,
} from "@/utils/agentToolIcons";
import { getTriggerLane } from "../../triggers/components/triggerDisplay";
import { enrichTriggers } from "../../triggers/components/triggerFeeds";
import type { LastTask } from "./AgentLastTask";
import AgentsList from "./AgentsList";
import { agentInbound } from "./inbound";

interface AgentsContentProps {
  searchQuery?: string;
  viewMode?: string;
}

export default async function AgentsContent({
  searchQuery = "",
  viewMode = "grid",
}: AgentsContentProps) {
  const t = await getTranslations("AgentsPage");
  const tCommon = await getTranslations("Common");

  const [
    agentsResult,
    modelInstancesResult,
    mcpInstancesResult,
    mcpServersResult,
    openApiConnectionsResult,
    tasksResult,
    triggersResult,
  ] = await Promise.all([
    listAgents(),
    listModelInstances(),
    listMCPServerInstances(),
    listMCPServers({ page_size: 100 }),
    listOpenAPIConnections(),
    getAllTasks(),
    listTriggers({ limit: 1000 }),
  ]);

  if (agentsResult.error) {
    return (
      <RetryEmptyState
        title={t("list.loadFailed")}
        description={apiErrorMessage(agentsResult, t("list.loadFailed"))}
      />
    );
  }

  const partialErrors = [
    [modelInstancesResult, t("list.loadModelsFailed")],
    [mcpInstancesResult, t("list.loadMcpInstancesFailed")],
    [mcpServersResult, t("list.loadMcpServersFailed")],
    [openApiConnectionsResult, t("list.loadOpenapiFailed")],
    [tasksResult, t("list.loadTasksFailed")],
    [triggersResult, t("list.loadTriggersFailed")],
  ] as const;
  const partialErrorMessages = partialErrors
    .filter(([result]) => result.error)
    .map(([result, label]) => apiErrorMessage(result, label));
  const partialErrorBlock =
    partialErrorMessages.length > 0 ? (
      <FormError>{partialErrorMessages.join("; ")}</FormError>
    ) : null;

  const agents = agentsResult.data ?? [];
  const modelInstances = modelInstancesResult.data ?? [];
  const mcpInstances = mcpInstancesResult.data ?? [];
  const mcpServersData = mcpServersResult.data;
  const openApiConnections = openApiConnectionsResult.data ?? [];
  const tasks = tasksResult.data ?? [];
  // Channel or event: what feeds a stream trigger decides its lane.
  const triggers = (
    await enrichTriggers(triggersResult.data ?? [], new Map())
  ).map((trigger) => ({ ...trigger, lane: getTriggerLane(trigger) }));

  const mcpServers: McpServer[] = Array.isArray(mcpServersData)
    ? (mcpServersData as McpServer[])
    : ((mcpServersData as { items?: McpServer[] } | null | undefined)?.items ??
      []);
  const mcpInstanceList = (mcpInstances as McpInstance[]) ?? [];
  const openApiConnectionList =
    (openApiConnections as OpenApiConnectionRef[]) ?? [];

  // Each agent's newest task among the workspace's latest ones.
  const lastTaskByAgent: Record<string, LastTask> = {};
  for (const task of tasks) {
    if (!task.agent_id) continue;
    const seen = lastTaskByAgent[task.agent_id];
    if (!seen || task.created_at > seen.created_at) {
      lastTaskByAgent[task.agent_id] = {
        description: task.description,
        status: task.status,
        created_at: task.created_at,
      };
    }
  }

  // The API response already carries the generated Agent contract; this route
  // only adds model metadata and tool icons for display.
  const agentList = agents;
  const models = (modelInstances ?? []) as Array<{
    id: string;
    provider_name?: string | null;
    provider_icon_url?: string | null;
    model_display_name?: string | null;
    config_name?: string | null;
  }>;

  const enrichedAgents = agentList.map((agent) => {
    const model = models.find((m) => m.id === agent.model_id);
    // An agent on a client's runner runs the CLI's model, not a platform model instance.
    const model_info = agent.client
      ? {
          provider_name: agent.client.name,
          provider_icon_url: undefined,
          model_display_name: agent.client.default_model || undefined,
          config_name: undefined,
        }
      : model
        ? {
            provider_name: model.provider_name || undefined,
            provider_icon_url: model.provider_icon_url || undefined,
            model_display_name: model.model_display_name || undefined,
            config_name: model.config_name || undefined,
          }
        : undefined;
    const last_task = lastTaskByAgent[agent.id] ?? null;
    const tool_icons = resolveAgentToolIcons(agent, {
      mcpInstances: mcpInstanceList,
      mcpServers,
      openApiConnections: openApiConnectionList,
    });
    const inbound = agentInbound(agent, triggers, agents);
    return { ...agent, model_info, last_task, tool_icons, inbound };
  });

  // Filter agents based on search query
  let filteredAgents = enrichedAgents;
  if (searchQuery.trim()) {
    const query = searchQuery.toLowerCase();
    filteredAgents = enrichedAgents.filter(
      (agent) =>
        agent.name?.toLowerCase().includes(query) ||
        agent.description?.toLowerCase().includes(query) ||
        agent.model_info?.provider_name?.toLowerCase().includes(query) ||
        agent.model_info?.model_display_name?.toLowerCase().includes(query) ||
        agent.model_info?.config_name?.toLowerCase().includes(query)
    );
  }

  // Handle empty states
  if (enrichedAgents.length === 0) {
    return (
      <div className="space-y-4">
        {partialErrorBlock}
        <EmptyState
          title={t("noAgentsTitle")}
          visual={<AgentsScene />}
          description={t("noAgentsDescription")}
          hints={[
            { text: t("noAgentsHintBuild"), href: "/agents/create" },
            { text: t("noAgentsHintInstall"), href: "/explore?type=agents" },
          ]}
          action={{ label: t("createAgent"), href: "/agents/create" }}
        />
        <CatalogSuggestions type="agents" />
      </div>
    );
  }

  if (filteredAgents.length === 0) {
    return (
      <div className="space-y-4">
        {partialErrorBlock}
        <EmptyState
          title={t("noMatchingAgents")}
          description={`${t("noMatchingAgentsDescription")}: "${searchQuery}"`}
          variant="noMatches"
          action={{ label: tCommon("clearSearch"), href: "/agents" }}
        />
      </div>
    );
  }

  if (partialErrorBlock) {
    return (
      <div className="space-y-4">
        {partialErrorBlock}
        <AgentsList initialAgents={filteredAgents} viewMode={viewMode} />
      </div>
    );
  }

  return <AgentsList initialAgents={filteredAgents} viewMode={viewMode} />;
}
