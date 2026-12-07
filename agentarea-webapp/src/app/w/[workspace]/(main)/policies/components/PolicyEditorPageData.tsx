import { getTranslations } from "next-intl/server";
import { notFound } from "next/navigation";
import type { RegistryResponse } from "@/api/client/types.gen";
import { AdminOnlyState } from "@/components/AdminOnlyState";
import ContentBlock from "@/components/ContentBlock/ContentBlock";
import RetryEmptyState from "@/components/EmptyState/RetryEmptyState";
import {
  listAgents,
  listMCPServerInstances,
  listMCPServers,
  listOpenAPIConnections,
  listPolicies,
  listRegistries,
  listWorkspaceMembers,
  type WorkspaceMember,
} from "@/lib/api";
import { apiErrorMessage } from "@/lib/api-errors";
import { getAuthContext } from "@/lib/getAuthContext";
import type { McpInstance, McpServer } from "@/lib/mcp/resolveMcpRef";
import { getViewerCapabilities } from "@/lib/workspace-context";
import type { Policy } from "@/types/policies";
import PolicyEditor, { type PolicyEditorTarget } from "./PolicyEditor";

interface OpenAPIConnectionLike {
  id: string;
  name: string;
  available_tools?: Array<{
    name: string;
    description?: string | null;
    inputSchema?: unknown;
  }> | null;
}

interface MemberLike {
  user_id: string;
  email?: string | null;
  display_name?: string | null;
}

interface AgentLike {
  id: string;
  name: string;
  icon?: string | null;

  tools?: Array<{
    type?: string | null;
    name?: string | null;
    settings?: Record<string, unknown> | null;
  }> | null;
  tools_config?: {
    builtin_tools?: Array<Record<string, unknown>> | null;
    mcp_server_configs?: Array<Record<string, unknown>> | null;
    openapi_configs?: Array<Record<string, unknown>> | null;
  } | null;
}

type RegistryLike = Pick<
  RegistryResponse,
  "id" | "name" | "trust" | "registry_type"
>;

const INSTALLABLE_TYPES = new Set(["skills", "agents"]);

interface PolicyEditorPageDataProps {
  policyId?: string;
  /** A new policy started from this agent's tab: aimed at it, back to the tab on save. */
  agentId?: string;
}

export async function PolicyEditorPageData({
  policyId,
  agentId,
}: PolicyEditorPageDataProps) {
  const t = await getTranslations("PoliciesPage.editor");
  const title = policyId ? t("titles.edit") : t("titles.newPolicy");
  const header = {
    breadcrumb: [
      { label: t("breadcrumbPolicies"), href: "/policies" },
      { label: title },
    ],
  };

  const { canAdminister } = await getViewerCapabilities();
  if (!canAdminister) {
    return (
      <ContentBlock header={header}>
        <AdminOnlyState what="policyEditor" />
      </ContentBlock>
    );
  }

  let policies: Policy[] = [];
  let agents: AgentLike[] = [];
  let mcpInstances: McpInstance[] = [];
  let mcpServers: McpServer[] = [];
  let openapiConnections: OpenAPIConnectionLike[] = [];
  let members: MemberLike[] = [];
  let registries: RegistryLike[] = [];
  const authContext = await getAuthContext();

  const [
    policiesRes,
    agentsRes,
    mcpInstancesRes,
    mcpServersRes,
    openapiConnectionsRes,
    membersRes,
    registriesRes,
  ] = await Promise.all([
    listPolicies().catch((reason) => ({
      data: null,
      error: reason,
      status: undefined,
    })),
    listAgents().catch((reason) => ({ data: null, error: reason })),
    listMCPServerInstances().catch((reason) => ({ data: null, error: reason })),
    listMCPServers({ page_size: 100 }).catch((reason) => ({
      data: null,
      error: reason,
    })),
    listOpenAPIConnections().catch((reason) => ({
      data: null,
      error: reason,
    })),
    listWorkspaceMembers().catch((reason) => ({ data: null, error: reason })),
    listRegistries().catch((reason) => ({ data: null, error: reason })),
  ]);

  if (policiesRes.error) {
    console.error("Failed to fetch policies:", policiesRes.error);
    if (policyId) {
      return (
        <ContentBlock header={header}>
          <RetryEmptyState
            title={t("loadFailedTitle")}
            description={apiErrorMessage(policiesRes, t("loadFailed"))}
            iconsType="audit"
          />
        </ContentBlock>
      );
    }
  } else {
    policies = ((policiesRes.data as Policy[] | null) ?? []) as Policy[];
  }

  if (agentsRes.error) {
    console.error("Failed to load agents for policy editor:", agentsRes.error);
  } else {
    agents = ((agentsRes.data as AgentLike[] | null) ?? []).map((agent) => ({
      id: agent.id,
      name: agent.name,
      icon: agent.icon,
      tools: Array.isArray(agent.tools) ? agent.tools : null,
      tools_config:
        agent.tools_config && typeof agent.tools_config === "object"
          ? agent.tools_config
          : null,
    }));
  }

  if (mcpInstancesRes.error) {
    console.error(
      "Failed to load MCP instances for policy editor:",
      mcpInstancesRes.error
    );
  } else {
    mcpInstances = ((mcpInstancesRes.data as McpInstance[] | null) ??
      []) as McpInstance[];
  }

  if (mcpServersRes.error) {
    console.error(
      "Failed to load MCP servers for policy editor:",
      mcpServersRes.error
    );
  } else {
    const data = mcpServersRes.data as
      | McpServer[]
      | { items?: McpServer[] }
      | null;
    mcpServers = Array.isArray(data) ? data : (data?.items ?? []);
  }

  if (openapiConnectionsRes.error) {
    console.error(
      "Failed to load OpenAPI connections for policy editor:",
      openapiConnectionsRes.error
    );
  } else {
    openapiConnections = ((openapiConnectionsRes.data as
      | OpenAPIConnectionLike[]
      | null) ?? []) as OpenAPIConnectionLike[];
  }

  if (membersRes.error) {
    console.error(
      "Failed to load members for policy editor:",
      membersRes.error
    );
  } else {
    members = (
      ((membersRes.data as WorkspaceMember[] | null) ?? []) as WorkspaceMember[]
    ).map((member) => ({
      user_id: member.user_id,
      email: member.email,
      display_name: member.display_name,
    }));
  }

  if (registriesRes.error) {
    console.error(
      "Failed to load registries for policy editor:",
      registriesRes.error
    );
  } else {
    // Install rules decide skill and agent installs; those are the
    // registries a rule can name.
    registries = (registriesRes.data ?? [])
      .filter((registry) => INSTALLABLE_TYPES.has(registry.registry_type))
      .map(({ id, name, trust, registry_type }) => ({
        id,
        name,
        trust,
        registry_type,
      }));
  }

  if (
    authContext.userId &&
    !members.some((member) => member.user_id === authContext.userId)
  ) {
    members = [
      {
        user_id: authContext.userId,
        email: authContext.email,
        display_name:
          authContext.name || authContext.email || authContext.username || null,
      },
      ...members,
    ];
  }

  const target = resolveTarget({ policyId, agentId, policies });
  if (!target) notFound();
  if (agentId && !agentsRes.error && !agents.some((a) => a.id === agentId)) {
    notFound();
  }

  return (
    <ContentBlock header={header}>
      <PolicyEditor
        target={target}
        agents={agents}
        mcpInstances={mcpInstances}
        mcpServers={mcpServers}
        openapiConnections={openapiConnections}
        members={members}
        registries={registries}
        workspaceId={authContext.workspaceId}
        returnHref={agentId ? `/agents/${agentId}/policies` : undefined}
      />
    </ContentBlock>
  );
}

function resolveTarget({
  policyId,
  agentId,
  policies,
}: {
  policyId?: string;
  agentId?: string;
  policies: Policy[];
}): PolicyEditorTarget | null {
  if (policyId) {
    const policy = policies.find((item) => item.id === policyId);
    return policy ? { mode: "edit", policy } : null;
  }
  if (agentId) return { mode: "create-agent", agentId };

  return { mode: "create-workspace" };
}
