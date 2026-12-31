import { client as serverClient } from "@/api/client/client.gen";
import * as sdk from "@/api/client/sdk.gen";
import type {
  A2UiActionPayload,
  AgentareaApiApiV1ModelSpecsModelSpecResponse,
  AgentCreateRequest,
  AgentResponse,
  AgentUpdate,
  AnalyzeRequest,
  TaskResponse as ApiTaskResponse,
  CatalogConnectRequest,
  ClientUpdate,
  ConnectionAccountsRequest,
  ConnectionConsumer,
  ConnectionCreate,
  ConnectionResponse,
  ConnectionUpdate,
  ConnectSessionRequest,
  ContinueTaskPayload,
  CreateInvitationBody,
  CreateProjectDirectoryRequest,
  CreateWalletRequest,
  CreateWorkspaceDirectoryRequest,
  DataplaneJoinTokenCreate,
  EgressExitCreate,
  EgressExitUpdate,
  FolderLinkResponse,
  FolderLinkSet,
  FolderPermissionCreate,
  FolderPermissionResponse,
  FolderPermissionUpdate,
  FundWalletRequest,
  GetAllTasksV1TasksGetData,
  GetInboxItemsV1InboxGetData,
  HttpValidationError,
  InstallRequest,
  InvitationCreatedResponse,
  InvitationPreviewResponse,
  InvitationResponse,
  ListMyInboxV1MeInboxGetData,
  ListMyTasksV1MeTasksGetData,
  ListPolicyRulesV1PoliciesGetData,
  ListRelationshipsV1AccessControlRelationshipsGetData,
  ListToolCallApprovalsV1ToolCallApprovalsGetData,
  ListWorkspaceEventsV1StreamsEventsGetData,
  McpServerCreate,
  McpServerInstanceCreate,
  McpServerInstanceResponse,
  McpServerInstanceUpdate,
  McpServerResponse,
  McpServerUpdate,
  MemberResponse,
  MemberWorkResponse,
  ModelInstanceBulkCreateRequest,
  ModelInstanceCreate,
  ModelInstanceResponse,
  ModelKind,
  ModelSpecCreate,
  ModelSpecUpdate,
  OAuthConsentDecision,
  PaginatedResponseSkillResponse,
  PolicyRuleCreateRequest,
  PolicyRuleUpdateRequest,
  PrincipalResponse,
  ProjectCreate,
  ProjectResponse,
  ProjectUpdate,
  ProviderConfigCreate,
  ProviderConfigResponse,
  ProviderConfigUpdate,
  ProviderSpecResponse,
  ProviderSpecWithModelsResponse,
  RemoveMemberV1MembersUserIdDeleteData,
  RestoreWorkspaceV1WorkspacesWorkspaceRestorePostErrors,
  RestoreWorkspaceV1WorkspacesWorkspaceRestorePostResponses,
  ScheduleTaskCreate,
  SidebarPin,
  SkillContentResponse,
  SkillCreateRequest,
  SkillFileResponse,
  SkillResponse,
  SkillUpdateRequest,
  SourceCreate,
  SourceUpdate,
  StreamCreate,
  TaskCreate,
  ToolCallApprovalDecision,
  TriggerCreate,
  TriggerType,
  TriggerUpdate,
  UpdateWalletRequest,
  UploadPlanRequest,
  WorkspaceRegistryCreate,
  WorkspaceRegistryUpdate,
} from "@/api/client/types.gen";
import {
  readMcpInstance,
  readOpenApiConnection,
} from "@/app/w/[workspace]/(main)/connections/connection-item";
import { apiErrorMessage } from "@/lib/api-errors";
import { SPEC_IDS_PER_REQUEST, specIdBatches } from "@/lib/mcp/specIds";

function withStatus<TData, TError>(result: {
  data?: TData;
  error?: TError;
  response?: Response;
}) {
  return {
    data: result.data,
    error: result.error,
    status: result.response?.status,
  };
}

export const listAgents = async () => {
  const result = await sdk.listAgentsV1AgentsGet({
    client: serverClient,
  });
  return withStatus(result);
};

export const createAgent = async (agent: AgentCreateRequest) => {
  const result = await sdk.createAgentV1AgentsPost({
    client: serverClient,
    body: agent,
  });
  return withStatus(result);
};

export const listAgentPresets = async () => {
  const { data, error } = await sdk.listAgentPresetsV1AgentsPresetsGet({
    client: serverClient,
  });
  return { data, error };
};

export const getAgent = async (agentId: string) => {
  const result = await sdk.getAgentV1AgentsAgentIdGet({
    client: serverClient,
    path: { agent_id: agentId },
  });
  return withStatus(result);
};

export const deleteAgent = async (agentId: string) => {
  const { data, error } = await sdk.deleteAgentV1AgentsAgentIdDelete({
    client: serverClient,
    path: { agent_id: agentId },
  });
  return { data, error };
};

export const restoreAgent = async (agentId: string) => {
  const result = await sdk.restoreAgentV1AgentsAgentIdRestorePost({
    client: serverClient,
    path: { agent_id: agentId },
  });
  return withStatus(result);
};

/** Every saved version of the agent, newest first. */
export const listAgentVersions = async (agentId: string) => {
  const result = await sdk.listAgentVersionsV1AgentsAgentIdVersionsGet({
    client: serverClient,
    path: { agent_id: agentId },
  });
  return withStatus(result);
};

export const getAgentVersion = async (agentId: string, number: number) => {
  const result = await sdk.getAgentVersionV1AgentsAgentIdVersionsNumberGet({
    client: serverClient,
    path: { agent_id: agentId, number },
  });
  return withStatus(result);
};

export const restoreAgentVersion = async (
  agentId: string,
  number: number,
  skipMissing: boolean
) => {
  const result =
    await sdk.restoreAgentVersionV1AgentsAgentIdVersionsNumberRestorePost({
      client: serverClient,
      path: { agent_id: agentId, number },
      query: { skip_missing: skipMissing },
    });
  return withStatus(result);
};

export const installAgent = async (agentId: string) => {
  const result = await sdk.installAgentV1AgentsAgentIdInstallPost({
    client: serverClient,
    path: { agent_id: agentId },
  });
  return withStatus(result);
};

export const updateAgent = async (agentId: string, agent: AgentUpdate) => {
  const result = await sdk.updateAgentV1AgentsAgentIdPatch({
    client: serverClient,
    path: { agent_id: agentId },
    body: agent,
  });
  return withStatus(result);
};

export const listRegistries = async (params?: {
  registry_type?: string;
  active_only?: boolean;
}) => {
  const { data, error } = await sdk.listRegistriesV1RegistriesGet({
    client: serverClient,
    query: params,
  });
  return { data, error };
};

// The platform's active registries, which every workspace sees and only the
// operator changes.
export const listPlatformRegistries = async () => {
  const result = await sdk.listRegistriesV1RegistriesGet({
    client: serverClient,
    query: { scope: "platform", active_only: true },
  });
  return withStatus(result);
};

// The workspace's own registries (ADR-0044); the platform's are listed by
// listRegistries above.
export const listWorkspaceRegistries = async () => {
  const result = await sdk.listWorkspaceRegistriesV1WorkspaceRegistriesGet({
    client: serverClient,
  });
  return withStatus(result);
};

export const createWorkspaceRegistry = async (
  body: WorkspaceRegistryCreate
) => {
  const result = await sdk.createWorkspaceRegistryV1WorkspaceRegistriesPost({
    client: serverClient,
    body,
  });
  return withStatus(result);
};

export const updateWorkspaceRegistry = async (
  registryId: string,
  body: WorkspaceRegistryUpdate
) => {
  const result =
    await sdk.updateWorkspaceRegistryV1WorkspaceRegistriesRegistryIdPatch({
      client: serverClient,
      path: { registry_id: registryId },
      body,
    });
  return withStatus(result);
};

export const deleteWorkspaceRegistry = async (registryId: string) => {
  const result =
    await sdk.deleteWorkspaceRegistryV1WorkspaceRegistriesRegistryIdDelete({
      client: serverClient,
      path: { registry_id: registryId },
    });
  return withStatus(result);
};

export const syncWorkspaceRegistry = async (registryId: string) => {
  const result =
    await sdk.syncWorkspaceRegistryV1WorkspaceRegistriesRegistryIdSyncPost({
      client: serverClient,
      path: { registry_id: registryId },
    });
  return withStatus(result);
};

// Egress exits: the proxies a workspace's container MCP instances leave
// through. A deployment without them answers every route 404; read the list
// through getEgressExits (@/lib/egress-exits), which says so.
export const listEgressExits = async () => {
  const result = await sdk.listEgressExitsV1EgressExitsGet({
    client: serverClient,
  });
  return withStatus(result);
};

// A workspace's own machines (data planes): only its admins may list them, so
// a member is answered 403.
export const listDataplanes = async () => {
  const result = await sdk.listDataplanesV1DataplanesGet({
    client: serverClient,
  });
  return withStatus(result);
};

/** A token that admits machines into the workspace. Only this answer holds it. */
export const createDataplaneJoinToken = async (
  body: DataplaneJoinTokenCreate
) => {
  const result = await sdk.createDataplaneJoinTokenV1DataplanesJoinTokensPost({
    client: serverClient,
    body,
  });
  return withStatus(result);
};

/** Revoke a machine: its key stops working and its harness clients are unbound. */
export const revokeDataplane = async (dataplaneId: string) => {
  const result = await sdk.revokeDataplaneV1DataplanesDataplaneIdDelete({
    client: serverClient,
    path: { dataplane_id: dataplaneId },
  });
  return withStatus(result);
};

export const createEgressExit = async (body: EgressExitCreate) => {
  const result = await sdk.createEgressExitV1EgressExitsPost({
    client: serverClient,
    body,
  });
  return withStatus(result);
};

export const updateEgressExit = async (
  exitId: string,
  body: EgressExitUpdate
) => {
  const result = await sdk.updateEgressExitV1EgressExitsExitIdPatch({
    client: serverClient,
    path: { exit_id: exitId },
    body,
  });
  return withStatus(result);
};

export const deleteEgressExit = async (exitId: string) => {
  const result = await sdk.deleteEgressExitV1EgressExitsExitIdDelete({
    client: serverClient,
    path: { exit_id: exitId },
  });
  return withStatus(result);
};

export const listRegistryItems = async (
  registryId: string,
  params?: { limit?: number; offset?: number }
) => {
  const { data, error } =
    await sdk.listRegistryItemsV1RegistriesRegistryIdItemsGet({
      client: serverClient,
      path: { registry_id: registryId },
      query: params,
    });
  return { data, error };
};

export const getCatalogItem = async (itemId: string) => {
  const result = await sdk.getCatalogItemV1RegistriesCatalogItemsItemIdGet({
    client: serverClient,
    path: { item_id: itemId },
  });
  return withStatus(result);
};

export const analyzeBundle = async (body: AnalyzeRequest) => {
  const result = await sdk.analyzeBundleV1BundlesAnalyzePost({
    client: serverClient,
    body,
  });
  return withStatus(result);
};

export const installBundle = async (body: InstallRequest) => {
  const result = await sdk.installBundleV1BundlesInstallPost({
    client: serverClient,
    body,
  });
  return withStatus(result);
};

export const listAgentTasks = async (
  agentId: string,
  query?: { limit?: number }
) => {
  const { data, error } = await sdk.listAgentTasksV1AgentsAgentIdTasksGet({
    client: serverClient,
    path: { agent_id: agentId },
    query,
  });
  return { data, error };
};

export const createAgentTask = async (agentId: string, task: TaskCreate) => {
  // Use the synchronous (non-streaming) endpoint: it returns the created
  // task as JSON (including its id) right after the workflow is started,
  // so callers can redirect to /tasks/{id}. The bare POST /tasks/ returns
  // an SSE stream, which a JSON client cannot parse — the task gets created
  // but no id is ever returned.
  const { data, error } =
    await sdk.createTaskForAgentSyncV1AgentsAgentIdTasksSyncPost({
      client: serverClient,
      path: { agent_id: agentId },
      body: task,
    });
  return { data, error };
};

export const scheduleAgentTask = async (
  agentId: string,
  task: ScheduleTaskCreate
) => {
  const result = await sdk.scheduleTaskForAgentV1AgentsAgentIdTasksSchedulePost(
    {
      client: serverClient,
      path: { agent_id: agentId },
      body: task,
    }
  );
  return withStatus(result);
};

export const getAgentTask = async (agentId: string, taskId: string) => {
  const result = await sdk.getAgentTaskV1AgentsAgentIdTasksTaskIdGet({
    client: serverClient,
    path: { agent_id: agentId, task_id: taskId },
  });
  return withStatus(result);
};

export const getAgentTaskById = async (agentId: string, taskId: string) => {
  const result = await sdk.getAgentTaskV1AgentsAgentIdTasksTaskIdGet({
    client: serverClient,
    path: { agent_id: agentId, task_id: taskId },
  });
  return withStatus(result);
};

export const cancelAgentTask = async (agentId: string, taskId: string) => {
  const { data, error } =
    await sdk.cancelAgentTaskV1AgentsAgentIdTasksTaskIdDelete({
      client: serverClient,
      path: { agent_id: agentId, task_id: taskId },
    });
  return { data, error };
};

export const retryAgentTask = async (agentId: string, taskId: string) => {
  const { data, error } =
    await sdk.retryAgentTaskV1AgentsAgentIdTasksTaskIdRetryPost({
      client: serverClient,
      path: { agent_id: agentId, task_id: taskId },
    });
  return { data, error };
};

export const getAgentTaskStatus = async (agentId: string, taskId: string) => {
  const response =
    await sdk.getAgentTaskStatusV1AgentsAgentIdTasksTaskIdStatusGet({
      client: serverClient,
      path: { agent_id: agentId, task_id: taskId },
    });
  return {
    data: response.data as
      | {
          task_id: string;
          agent_id: string;
          execution_id: string;
          status: string;
          start_time?: string;
          end_time?: string;
          execution_time?: string;
          error?: string;
          result?: unknown;
          message?: string;
          artifacts?: unknown;
          session_id?: string;
          usage_metadata?: unknown;
        }
      | undefined,
    error: response.error,
    status: response.response?.status,
  };
};

export const listTaskArtifacts = async (agentId: string, taskId: string) => {
  const result =
    await sdk.listTaskArtifactsV1AgentsAgentIdTasksTaskIdArtifactsGet({
      client: serverClient,
      path: { agent_id: agentId, task_id: taskId },
    });
  return withStatus(result);
};

export const listTaskSandboxFiles = async (
  agentId: string,
  taskId: string,
  prefix = ""
) => {
  const result =
    await sdk.listTaskSandboxFilesV1AgentsAgentIdTasksTaskIdSandboxFilesGet({
      client: serverClient,
      path: { agent_id: agentId, task_id: taskId },
      query: { prefix },
    });
  return withStatus(result);
};

export const pauseAgentTask = async (agentId: string, taskId: string) => {
  const { data, error } =
    await sdk.pauseAgentTaskV1AgentsAgentIdTasksTaskIdPausePost({
      client: serverClient,
      path: { agent_id: agentId, task_id: taskId },
    });
  return { data, error };
};

export const resumeAgentTask = async (agentId: string, taskId: string) => {
  const { data, error } =
    await sdk.resumeAgentTaskV1AgentsAgentIdTasksTaskIdResumePost({
      client: serverClient,
      path: { agent_id: agentId, task_id: taskId },
    });
  return { data, error };
};

export const continueAgentTask = async (
  taskId: string,
  body: ContinueTaskPayload
) => {
  const { data, error } =
    await sdk.continueTaskExecutionV1TasksTaskIdContinuePost({
      client: serverClient,
      path: { task_id: taskId },
      body,
    });
  return { data, error };
};

export const sendTaskCommand = async (
  agentId: string,
  taskId: string,
  payload: { command: string; [key: string]: unknown }
) => {
  const { data, error } =
    await sdk.sendTaskCommandV1AgentsAgentIdTasksTaskIdCommandPost({
      client: serverClient,
      path: { agent_id: agentId, task_id: taskId },
      body: payload,
    });
  return { data, error };
};

export const sendA2UIAction = async (
  agentId: string,
  taskId: string,
  payload: A2UiActionPayload
) => {
  const result =
    await sdk.sendA2UiActionV1AgentsAgentIdTasksTaskIdA2UiActionPost({
      client: serverClient,
      path: { agent_id: agentId, task_id: taskId },
      body: payload,
    });
  return withStatus(result);
};

/**
 * `workspace` names the task's workspace when it is not the page's: the
 * client fills `{workspace}` from the path like any other parameter, so the
 * page's is not used.
 */
export const resolveEscalation = async (
  agentId: string,
  taskId: string,
  escalationId: string,
  approved: boolean,
  comment: string = "",
  workspace?: string
) => {
  const path = {
    agent_id: agentId,
    task_id: taskId,
    ...(workspace ? { workspace } : {}),
  };
  const { data, error } =
    await sdk.resolveTaskEscalationV1AgentsAgentIdTasksTaskIdResolveEscalationPost(
      {
        client: serverClient,
        path,
        body: { escalation_id: escalationId, approved, comment },
      }
    );
  return { data, error };
};

/** Take a blocked task off the inbox; `workspace` as for resolveEscalation. */
export const dismissTask = async (
  agentId: string,
  taskId: string,
  workspace?: string
) => {
  const path = {
    agent_id: agentId,
    task_id: taskId,
    ...(workspace ? { workspace } : {}),
  };
  const { data, error } =
    await sdk.dismissAgentTaskV1AgentsAgentIdTasksTaskIdDismissPost({
      client: serverClient,
      path,
    });
  return { data, error };
};

export const getToolCallApproval = async (approvalId: string) => {
  const result = await sdk.getToolCallApprovalV1ToolCallApprovalsApprovalIdGet({
    client: serverClient,
    path: { approval_id: approvalId },
  });
  return withStatus(result);
};

export const listToolCallApprovals = async (
  query?: ListToolCallApprovalsV1ToolCallApprovalsGetData["query"]
) => {
  const result = await sdk.listToolCallApprovalsV1ToolCallApprovalsGet({
    client: serverClient,
    query,
  });
  return withStatus(result);
};

export const decideToolCallApproval = async (
  approvalId: string,
  body: ToolCallApprovalDecision
) => {
  const result =
    await sdk.decideToolCallApprovalV1ToolCallApprovalsApprovalIdDecidePost({
      client: serverClient,
      path: { approval_id: approvalId },
      body,
    });
  return withStatus(result);
};

export const listPendingEscalations = async (
  agentId: string,
  taskId: string
) => {
  const { data, error } =
    await sdk.listPendingEscalationsV1AgentsAgentIdTasksTaskIdEscalationsGet({
      client: serverClient,
      path: { agent_id: agentId, task_id: taskId },
    });
  return { data, error };
};

export const submitTaskInput = async (
  agentId: string,
  taskId: string,
  submission: {
    input_request_id: string;
    answers: Record<string, unknown>;
    secrets: Record<string, string | { value: string; secret_name?: string }>;
  }
) => {
  const { data, error } =
    await sdk.submitTaskInputV1AgentsAgentIdTasksTaskIdInputPost({
      client: serverClient,
      path: { agent_id: agentId, task_id: taskId },
      body: submission,
    });
  return { data, error };
};

export const getAgentTaskEvents = async (
  agentId: string,
  taskId: string,
  options: {
    page?: number;
    page_size?: number;
    event_type?: string;
  } = {}
) => {
  const result = await sdk.getTaskEventsV1AgentsAgentIdTasksTaskIdEventsGet({
    client: serverClient,
    path: { agent_id: agentId, task_id: taskId },
    query: {
      page: options.page || 1,
      page_size: options.page_size || 50,
      ...(options.event_type && { event_type: options.event_type }),
    },
  });
  return withStatus(result);
};

export const listMCPServers = async (params?: {
  status?: string;
  is_public?: boolean;
  tag?: string;
  ids?: string[];
  page?: number;
  page_size?: number;
  search?: string;
}) => {
  const { data, error } = await sdk.listMcpServersV1McpServersGet({
    client: serverClient,
    query: params,
  });
  return { data, error };
};

/** Exactly these specs, workspace or catalog alike, e.g. those instances use. */
export const listMCPServerSpecs = async (
  specIds: readonly (string | null | undefined)[]
): Promise<{ data?: McpServerResponse[]; error?: unknown }> => {
  const pages = await Promise.all(
    specIdBatches(specIds).map((ids) =>
      listMCPServers({ ids, page_size: SPEC_IDS_PER_REQUEST })
    )
  );
  const failed = pages.find((page) => page.error);
  if (failed) return { error: failed.error };
  return { data: pages.flatMap((page) => page.data?.items ?? []) };
};

export const createMCPServer = async (server: McpServerCreate) => {
  const { data, error } = await sdk.createMcpServerV1McpServersPost({
    client: serverClient,
    body: server,
  });
  return { data, error };
};

export const getMCPServer = async (serverId: string) => {
  const result = await sdk.getMcpServerV1McpServersServerIdGet({
    client: serverClient,
    path: { server_id: serverId },
  });
  return withStatus(result);
};

export const deleteMCPServer = async (serverId: string) => {
  const { data, error } = await sdk.deleteMcpServerV1McpServersServerIdDelete({
    client: serverClient,
    path: { server_id: serverId },
  });
  return { data, error };
};

export const updateMCPServer = async (
  serverId: string,
  server: McpServerUpdate
) => {
  const { data, error } = await sdk.updateMcpServerV1McpServersServerIdPatch({
    client: serverClient,
    path: { server_id: serverId },
    body: server,
  });
  return { data, error };
};

export const deployMCPServer = async (serverId: string) => {
  const { data, error } =
    await sdk.deployMcpServerV1McpServersServerIdDeployPost({
      client: serverClient,
      path: { server_id: serverId },
    });
  return { data, error };
};

/**
 * The caller's MCP servers, read from the one connections list (ADR-0071).
 * A record that does not fit the MCP server schema is left out.
 */
export const listMCPServerInstances = async () => {
  const { data, error } = await listConnections("mcp");
  return {
    data: data?.flatMap((item) => readMcpInstance(item) ?? []),
    error,
  };
};

export const checkMCPServerInstanceConfiguration = async (checkRequest: {
  json_spec: Record<string, unknown>;
}) => {
  const { data, error } =
    await sdk.checkMcpConfigurationV1ConnectionsMcpCheckPost({
      client: serverClient,
      body: checkRequest,
    });
  return { data, error };
};

export const createMCPServerInstance = async ({
  name,
  description,
  ...mcp
}: McpServerInstanceCreate) => {
  const result = await createConnection({
    kind: "mcp",
    name,
    description,
    mcp,
  });
  return {
    data: result.data ? (readMcpInstance(result.data) ?? undefined) : undefined,
    error: result.error,
  };
};

/**
 * One MCP server by its connection id. An API connection, or a record that
 * does not fit the MCP server schema, is not one: it answers 404.
 */
export const getMCPServerInstance = async (instanceId: string) => {
  const result = await getConnection(instanceId);
  if (!result.data) return { ...result, data: undefined };
  const data = readMcpInstance(result.data);
  if (data) return { ...result, data };
  return {
    data: undefined,
    error: { detail: "This connection is not an MCP server" },
    status: 404,
  };
};

export const deleteMCPServerInstance = (instanceId: string) =>
  deleteConnection(instanceId);

export const updateMCPServerInstance = async (
  instanceId: string,
  { name, description, cost, ...mcp }: McpServerInstanceUpdate
) => {
  const result = await updateConnection(instanceId, {
    name,
    description,
    cost,
    mcp,
  });
  return {
    ...result,
    data: result.data ? (readMcpInstance(result.data) ?? undefined) : undefined,
  };
};

/** Shares a connection of either kind with the workspace, or takes it back. */
export const setConnectionSharing = async (
  connectionId: string,
  shared: boolean
) => {
  const result =
    await sdk.setConnectionSharingV1ConnectionsConnectionIdSharingPut({
      client: serverClient,
      path: { connection_id: connectionId },
      body: { shared },
    });
  return withStatus(result);
};

/** Who a personal connection is lent to; only its owner may ask. */
export const listConnectionPeople = async (connectionId: string) =>
  withStatus(
    await sdk.listConnectionPeopleV1ConnectionsConnectionIdPeopleGet({
      client: serverClient,
      path: { connection_id: connectionId },
    })
  );

/** Lends a personal connection to one member, or takes it back from them. */
export const lendConnection = async (
  connectionId: string,
  userId: string,
  lent: boolean
) => {
  const request = {
    client: serverClient,
    path: { connection_id: connectionId, user_id: userId },
  };
  return withStatus(
    lent
      ? await sdk.lendConnectionToPersonV1ConnectionsConnectionIdPeopleUserIdPut(
          request
        )
      : await sdk.withdrawConnectionFromPersonV1ConnectionsConnectionIdPeopleUserIdDelete(
          request
        )
  );
};

export const setConnectionAccounts = async (
  connectionId: string,
  accounts: ConnectionAccountsRequest["accounts"]
) => {
  const result =
    await sdk.setConnectionAccountsV1ConnectionsConnectionIdAccountsPut({
      client: serverClient,
      path: { connection_id: connectionId },
      body: { accounts },
    });
  return withStatus(result);
};

export const listConnectionAccounts = async (connectionId: string) => {
  const result =
    await sdk.listConnectionAccountsV1ConnectionsConnectionIdAccountsGet({
      client: serverClient,
      path: { connection_id: connectionId },
    });
  return withStatus(result);
};

export const confirmConnectionAccount = async (
  connectionId: string,
  accountId: string,
  endUserId: string
) => {
  const result =
    await sdk.confirmConnectionAccountV1ConnectionsConnectionIdAccountsAccountIdConfirmPost(
      {
        client: serverClient,
        path: { connection_id: connectionId, account_id: accountId },
        body: { end_user_id: endUserId },
      }
    );
  return withStatus(result);
};

export const deleteConnectionAccount = async (
  connectionId: string,
  accountId: string
) => {
  const result =
    await sdk.deleteConnectionAccountV1ConnectionsConnectionIdAccountsAccountIdDelete(
      {
        client: serverClient,
        path: { connection_id: connectionId, account_id: accountId },
      }
    );
  return withStatus(result);
};

export const createConnectSession = async (
  connectionId: string,
  body: ConnectSessionRequest
) => {
  const result =
    await sdk.createConnectSessionV1ConnectionsConnectionIdConnectSessionsPost({
      client: serverClient,
      path: { connection_id: connectionId },
      body,
    });
  return withStatus(result);
};

export const getConnectPage = async (token: string, host?: string) => {
  const result = await sdk.connectPageV1ConnectTokenGet({
    client: serverClient,
    path: { token },
    query: { host },
  });
  return withStatus(result);
};

export const startConnect = async (token: string, host?: string) => {
  const result = await sdk.connectStartV1ConnectTokenStartPost({
    client: serverClient,
    path: { token },
    query: { host },
  });
  return withStatus(result);
};

export const finishConnect = async (token: string, browserSecret: string) => {
  const result = await sdk.connectFinishV1ConnectFinishPost({
    client: serverClient,
    body: { token, browser_secret: browserSecret },
  });
  return withStatus(result);
};

export const verifyMCPServerInstance = async (instanceId: string) => {
  const result = await sdk.verifyConnectionV1ConnectionsConnectionIdVerifyPost({
    client: serverClient,
    path: { connection_id: instanceId },
  });
  return withStatus(result);
};

/**
 * Every connection of either kind the caller may read (ADR-0071): the list is
 * paged, so it is read page by page until `total` is reached.
 */
export const listConnections = async (kind?: ConnectionResponse["kind"]) => {
  const limit = 1000;
  const items: ConnectionResponse[] = [];
  for (;;) {
    const result = await sdk.listConnectionsV1ConnectionsGet({
      client: serverClient,
      query: { kind, limit, offset: items.length },
    });
    if (!result.data) return { ...withStatus(result), data: undefined };
    items.push(...result.data.items);
    if (result.data.items.length === 0 || items.length >= result.data.total) {
      return { ...withStatus(result), data: items };
    }
  }
};

export const getConnection = async (connectionId: string) => {
  const result = await sdk.getConnectionV1ConnectionsConnectionIdGet({
    client: serverClient,
    path: { connection_id: connectionId },
  });
  return withStatus(result);
};

export const createConnection = async (body: ConnectionCreate) => {
  const result = await sdk.createConnectionV1ConnectionsPost({
    client: serverClient,
    body,
  });
  return withStatus(result);
};

export const updateConnection = async (
  connectionId: string,
  body: ConnectionUpdate
) => {
  const result = await sdk.updateConnectionV1ConnectionsConnectionIdPatch({
    client: serverClient,
    path: { connection_id: connectionId },
    body,
  });
  return withStatus(result);
};

export const deleteConnection = async (connectionId: string) => {
  const result = await sdk.deleteConnectionV1ConnectionsConnectionIdDelete({
    client: serverClient,
    path: { connection_id: connectionId },
  });
  return withStatus(result);
};

export const listProviderSpecs = async (params?: { is_builtin?: boolean }) => {
  const { data, error } = await sdk.listProviderSpecsV1ProviderSpecsGet({
    client: serverClient,
    query: params,
  });
  return { data, error };
};

export const listProviderSpecsWithModels = async (params?: {
  is_builtin?: boolean;
}) => {
  const response =
    await sdk.listProviderSpecsWithModelsV1ProviderSpecsWithModelsGet({
      client: serverClient,
      query: params,
    });
  return withStatus(response);
};

export const getProviderSpec = async (providerSpecId: string) => {
  const { data, error } =
    await sdk.getProviderSpecV1ProviderSpecsProviderSpecIdGet({
      client: serverClient,
      path: { provider_spec_id: providerSpecId },
    });
  return { data, error };
};

export const getProviderSpecByKey = async (providerKey: string) => {
  const { data, error } =
    await sdk.getProviderSpecByKeyV1ProviderSpecsByKeyProviderKeyGet({
      client: serverClient,
      path: { provider_key: providerKey },
    });
  return { data, error };
};

export const listProviderConfigs = async (params?: {
  provider_spec_id?: string;
  is_active?: boolean;
}) => {
  const response = await sdk.listProviderConfigsV1ProviderConfigsGet({
    client: serverClient,
    query: params,
  });
  return withStatus(response);
};

export const createProviderConfig = async (config: ProviderConfigCreate) => {
  const result = await sdk.createProviderConfigV1ProviderConfigsPost({
    client: serverClient,
    body: config,
  });
  return withStatus(result);
};

export const getProviderConfig = async (
  id: string
): Promise<ProviderConfigResponse> => {
  const response = await sdk.getProviderConfigV1ProviderConfigsConfigIdGet({
    client: serverClient,
    path: { config_id: id },
  });

  if (!response.data) {
    const error = new Error(
      apiErrorMessage(withStatus(response), "Failed to load provider config")
    );
    (error as Error & { status?: number }).status = response.response?.status;
    throw error;
  }

  return response.data;
};

export const updateProviderConfig = async (
  configId: string,
  config: ProviderConfigUpdate
) => {
  const result = await sdk.updateProviderConfigV1ProviderConfigsConfigIdPut({
    client: serverClient,
    path: { config_id: configId },
    body: config,
  });
  return withStatus(result);
};

export const deleteProviderConfig = async (configId: string) => {
  const { data, error } =
    await sdk.deleteProviderConfigV1ProviderConfigsConfigIdDelete({
      client: serverClient,
      path: { config_id: configId },
    });
  return { data, error };
};

export const discoverModels = async (configId: string) => {
  const { data, error } =
    await sdk.discoverModelsV1ProviderConfigsConfigIdDiscoverPost({
      client: serverClient,
      path: { config_id: configId },
    });
  return { data, error };
};

export const startChatGptSignIn = async (configId: string) => {
  const { data, error } =
    await sdk.startChatgptSignInV1ProviderConfigsConfigIdChatgptSignInPost({
      client: serverClient,
      path: { config_id: configId },
    });
  return { data, error };
};

export const completeChatGptSignIn = async (configId: string) => {
  const { data, error } =
    await sdk.completeChatgptSignInV1ProviderConfigsConfigIdChatgptSignInCompletePost(
      {
        client: serverClient,
        path: { config_id: configId },
      }
    );
  return { data, error };
};

export const getPlanUsage = async (configId: string) => {
  const response = await sdk.getPlanUsageV1ProviderConfigsConfigIdPlanUsageGet({
    client: serverClient,
    path: { config_id: configId },
  });
  return withStatus(response);
};

export const discoverModelsPreview = async (body: {
  provider_key: string;
  api_key?: string | null;
  endpoint_url?: string | null;
}) => {
  const { data, error } =
    await sdk.discoverModelsPreviewV1ProviderConfigsDiscoverPreviewPost({
      client: serverClient,
      body,
    });
  return { data, error };
};

export const listModelSpecs = async (params?: {
  provider_spec_id?: string;
  is_active?: boolean;
  kind?: ModelKind;
}) => {
  const { data, error } = await sdk.listModelSpecsV1ModelSpecsGet({
    client: serverClient,
    query: params,
  });
  return { data, error };
};

export const createModelSpec = async (spec: ModelSpecCreate) => {
  const { data, error } = await sdk.createModelSpecV1ModelSpecsPost({
    client: serverClient,
    body: spec,
  });
  return { data, error };
};

export const getModelSpec = async (modelSpecId: string) => {
  const { data, error } = await sdk.getModelSpecV1ModelSpecsModelSpecIdGet({
    client: serverClient,
    path: { model_spec_id: modelSpecId },
  });
  return { data, error };
};

export const deleteModelSpec = async (modelSpecId: string) => {
  const { data, error } =
    await sdk.deleteModelSpecV1ModelSpecsModelSpecIdDelete({
      client: serverClient,
      path: { model_spec_id: modelSpecId },
    });
  return { data, error };
};

export const updateModelSpec = async (
  modelSpecId: string,
  spec: ModelSpecUpdate
) => {
  const { data, error } = await sdk.updateModelSpecV1ModelSpecsModelSpecIdPatch(
    { client: serverClient, path: { model_spec_id: modelSpecId }, body: spec }
  );
  return { data, error };
};

export const listModelSpecsByProvider = async (
  providerSpecId: string,
  params?: { is_active?: boolean }
) => {
  const { data, error } =
    await sdk.listModelSpecsByProviderV1ModelSpecsByProviderProviderSpecIdGet({
      client: serverClient,
      path: { provider_spec_id: providerSpecId },
      query: params,
    });
  return { data, error };
};

export const getModelSpecByProviderAndName = async (
  providerSpecId: string,
  modelName: string
) => {
  const { data, error } =
    await sdk.getModelSpecByProviderAndNameV1ModelSpecsByProviderProviderSpecIdModelNameGet(
      {
        client: serverClient,
        path: { provider_spec_id: providerSpecId, model_name: modelName },
      }
    );
  return { data, error };
};

export const upsertModelSpec = async (spec: ModelSpecCreate) => {
  const { data, error } = await sdk.upsertModelSpecV1ModelSpecsUpsertPost({
    client: serverClient,
    body: spec,
  });
  return { data, error };
};

export const listModelInstances = async (params?: {
  provider_config_id?: string;
  model_spec_id?: string;
  is_active?: boolean;
  kind?: ModelKind;
}) => {
  const result = await sdk.listModelInstancesV1ModelInstancesGet({
    client: serverClient,
    query: params,
  });
  return withStatus(result);
};

export const createModelInstance = async (instance: ModelInstanceCreate) => {
  const { data, error } = await sdk.createModelInstanceV1ModelInstancesPost({
    client: serverClient,
    body: instance,
  });
  return { data, error };
};

export const bulkCreateModelInstances = async (
  body: ModelInstanceBulkCreateRequest
) => {
  const { data, error } =
    await sdk.createModelInstancesBulkV1ModelInstancesBulkPost({
      client: serverClient,
      body,
    });
  return { data, error };
};

export const testModelInstance = async (testRequest: {
  provider_config_id: string;
  model_spec_id: string;
  test_message?: string;
}) => {
  const { data, error } =
    await sdk.validateModelInstanceV1ModelInstancesTestPost({
      client: serverClient,
      body: testRequest,
    });
  return { data, error };
};

export const getModelInstance = async (instanceId: string) => {
  const result = await sdk.getModelInstanceV1ModelInstancesInstanceIdGet({
    client: serverClient,
    path: { instance_id: instanceId },
  });
  return withStatus(result);
};

export const deleteModelInstance = async (instanceId: string) => {
  const { data, error } =
    await sdk.deleteModelInstanceV1ModelInstancesInstanceIdDelete({
      client: serverClient,
      path: { instance_id: instanceId },
    });
  return { data, error };
};

export const listAllTools = async (options?: {
  include?: "code" | "mcp" | "code,mcp";
  mcpInstanceId?: string;
}) => {
  const { data, error } = await sdk.getAllToolsV1AgentsToolsGet({
    client: serverClient,
    query: {
      include: options?.include,
      mcp_instance_id: options?.mcpInstanceId,
    },
  });
  return { data, error };
};

export type MCPInstanceConsumer = ConnectionConsumer;

export const getConnectionConsumers = async (connectionId: string) => {
  const result =
    await sdk.listConnectionConsumersV1ConnectionsConnectionIdConsumersGet({
      client: serverClient,
      path: { connection_id: connectionId },
    });
  return withStatus(result);
};

type ListSkillsOptions = {
  page?: number;
  page_size?: number;
  search?: string;
  source_type?: string;
  network_scope?: string;
  from_registry?: boolean;
};

type ListSkillsError = HttpValidationError | undefined;

/**
 * Unpaginated, this is the workspace's own skills and never the catalog: the
 * catalog holds ~150k skills, and walking it page by page cost ~1,500 requests
 * per call. Catalog skills are browsed paged, in Explore.
 */
export async function listSkills(
  options: ListSkillsOptions & { paginated: true; include_catalog?: boolean }
): Promise<{
  data: PaginatedResponseSkillResponse | undefined;
  error: ListSkillsError;
}>;
export async function listSkills(
  options?: ListSkillsOptions & { paginated?: false }
): Promise<{ data: SkillResponse[]; error: ListSkillsError }>;
export async function listSkills(
  options: ListSkillsOptions & {
    paginated?: boolean;
    include_catalog?: boolean;
  } = {}
) {
  const pageSize = options.page_size || (options.paginated ? 50 : 100);
  const includeCatalog = options.paginated
    ? (options.include_catalog ?? true)
    : false;
  const query = (page: number) => ({
    page,
    page_size: pageSize,
    include_catalog: includeCatalog,
    ...(options.search ? { search: options.search } : {}),
    ...(options.source_type ? { source_type: options.source_type } : {}),
    ...(options.network_scope ? { network_scope: options.network_scope } : {}),
    ...(options.from_registry !== undefined
      ? { from_registry: options.from_registry }
      : {}),
  });

  const { data, error } = await sdk.listSkillsV1SkillsGet({
    client: serverClient,
    query: query(options.page || 1),
  });

  if (options.paginated) {
    return { data, error };
  }

  const items = Array.isArray(data) ? data : data?.items || [];
  if (error || Array.isArray(data) || !data?.has_next) {
    return { data: items, error };
  }

  const allItems = [...items];
  let page = data.page || 1;
  let hasNext = Boolean(data.has_next);
  while (hasNext) {
    page += 1;
    const next = await sdk.listSkillsV1SkillsGet({
      client: serverClient,
      query: query(page),
    });
    if (next.error) {
      return { data: allItems, error: next.error };
    }

    const nextData = next.data;
    const nextItems = Array.isArray(nextData)
      ? nextData
      : nextData?.items || [];
    allItems.push(...nextItems);
    hasNext = !Array.isArray(nextData) && Boolean(nextData?.has_next);
  }

  return { data: allItems, error: null };
}

export const getSkill = async (skillId: string) => {
  const result = await sdk.getSkillV1SkillsSkillIdGet({
    client: serverClient,
    path: { skill_id: skillId },
  });
  return withStatus(result);
};

export const getSkillContent = async (skillId: string) => {
  const result = await sdk.getSkillContentV1SkillsSkillIdContentGet({
    client: serverClient,
    path: { skill_id: skillId },
  });
  return withStatus(result);
};

export const getSkillFiles = async (
  skillId: string,
  includeUrls: boolean = false
) => {
  const result = await sdk.listSkillFilesV1SkillsSkillIdFilesGet({
    client: serverClient,
    path: { skill_id: skillId },
    query: { include_urls: includeUrls },
  });
  return withStatus(result);
};

export const getSkillFile = async (
  skillId: string,
  filePath: string,
  options?: { redirect?: boolean }
) => {
  const result = await sdk.getSkillFileV1SkillsSkillIdFilesPathGet({
    client: serverClient,
    path: { skill_id: skillId, path: filePath },
    query:
      options?.redirect === undefined
        ? undefined
        : { redirect: options.redirect },
  });
  return withStatus(result);
};

export const createSkill = async (skill: {
  content?: string | null;
  github_url?: string | null;
  name?: string | null;
  description?: string | null;
}) => {
  const { data, error } = await sdk.createSkillV1SkillsPost({
    client: serverClient,
    body: skill,
  });
  return { data, error };
};

export const updateSkill = async (
  skillId: string,
  skill: {
    name?: string | null;
    description?: string | null;
    content?: string | null;
  }
) => {
  const { data, error } = await sdk.updateSkillV1SkillsSkillIdPut({
    client: serverClient,
    path: { skill_id: skillId },
    body: skill,
  });
  return { data, error };
};

export const installSkill = async (skillId: string) => {
  const result = await sdk.installSkillV1SkillsSkillIdInstallPost({
    client: serverClient,
    path: { skill_id: skillId },
  });
  return withStatus(result);
};

// Move an installed catalog skill to the catalog's current version. A skill
// edited here answers 409 unless the edit is to be discarded.
export const updateInstalledSkill = async (
  skillId: string,
  options: { discardChanges?: boolean } = {}
) => {
  const result = await sdk.updateInstalledSkillV1SkillsSkillIdUpdatePost({
    client: serverClient,
    path: { skill_id: skillId },
    query: options.discardChanges ? { discard_changes: true } : undefined,
  });
  return withStatus(result);
};

export const updateAllSkills = async () => {
  const result = await sdk.updateAllSkillsV1SkillsUpdateAllPost({
    client: serverClient,
  });
  return withStatus(result);
};

export const deleteSkill = async (skillId: string) => {
  const result = await sdk.deleteSkillV1SkillsSkillIdDelete({
    client: serverClient,
    path: { skill_id: skillId },
  });
  return withStatus(result);
};

export const listMCPAuthConfigs = async () => {
  const result = await sdk.listMcpAuthConfigsV1McpAuthConfigsGet({
    client: serverClient,
  });
  return withStatus(result);
};

export const createMCPAuthConfig = async (body: {
  name: string;
  description?: string;
  auth_type: string;
  config?: Record<string, unknown>;
  credentials?: Record<string, unknown>;
}) => {
  const result = await sdk.createMcpAuthConfigV1McpAuthConfigsPost({
    client: serverClient,
    body,
  });
  return withStatus(result);
};

export const listAPIKeys = async (agentId?: string) => {
  const result = await sdk.listApiKeysV1ApiKeysGet({
    client: serverClient,
    ...(agentId ? { query: { agent_id: agentId } } : {}),
  });
  return withStatus(result);
};

export const createAPIKey = async (body: {
  name: string;
  expires_in_days?: number;
  agent_id?: string;
  models_only?: boolean;
}) => {
  const { data, error } = await sdk.createApiKeyV1ApiKeysPost({
    client: serverClient,
    body,
  });
  return { data, error };
};

export const getAPIKey = async (tokenId: string) => {
  const { data, error } = await sdk.getApiKeyV1ApiKeysTokenIdGet({
    client: serverClient,
    path: { token_id: tokenId },
  });
  return { data, error };
};

export const readAgentCard = async (url: string) => {
  const { data, error } = await sdk.readAgentCardV1A2aAgentCardsPost({
    client: serverClient,
    body: { url },
  });
  return { data, error };
};

export const revokeAPIKey = async (tokenId: string) => {
  const { data, error } = await sdk.revokeApiKeyV1ApiKeysTokenIdDelete({
    client: serverClient,
    path: { token_id: tokenId },
  });
  return { data, error };
};

/**
 * Resolve principal ids (a row's `created_by`) into who they are.
 *
 * Deliberately a separate call rather than a field on each resource: names
 * change far more slowly than the rows referencing them, and a task list must
 * not fail because the identity provider is slow. Ids the backend cannot
 * resolve are simply absent from the response.
 */
export const resolvePrincipals = async (ids: string[]) => {
  if (ids.length === 0) {
    return { data: [] as Principal[], error: undefined };
  }
  const { data, error } = await sdk.resolvePrincipalsV1PrincipalsGet({
    client: serverClient,
    query: { ids },
  });
  return { data, error };
};

/** What the workspace's administrators pinned for all its members. */
export const listWorkspacePins = async () => {
  const { data, error } = await sdk.listWorkspacePinsV1PinsGet({
    client: serverClient,
  });
  return { data, error };
};

/** Replaces the pins every member sees; for administrators. */
export const setWorkspacePins = async (pins: SidebarPin[]) => {
  const { data, error } = await sdk.setWorkspacePinsV1PinsPut({
    client: serverClient,
    body: { pins },
  });
  return { data, error };
};

/** What the caller pinned for themselves in the workspace, in their order. */
export const listMyPins = async () => {
  const { data, error } = await sdk.listMyPinsV1MePinsGet({
    client: serverClient,
  });
  return { data, error };
};

/** Replaces the caller's pins with these, in this order. */
export const setMyPins = async (pins: SidebarPin[]) => {
  const { data, error } = await sdk.setMyPinsV1MePinsPut({
    client: serverClient,
    body: { pins },
  });
  return { data, error };
};

export const listTriggers = async (params?: {
  agent_id?: string;
  trigger_type?: TriggerType;
  active_only?: boolean;
  limit?: number;
}) => {
  const { data, error } = await sdk.listTriggersV1TriggersGet({
    client: serverClient,
    query: params,
  });
  return { data, error };
};

export const createTrigger = async (body: TriggerCreate) => {
  const { data, error } = await sdk.createTriggerV1TriggersPost({
    client: serverClient,
    body,
  });
  return { data, error };
};

export const getTrigger = async (triggerId: string) => {
  const result = await sdk.getTriggerV1TriggersTriggerIdGet({
    client: serverClient,
    path: { trigger_id: triggerId },
  });
  return withStatus(result);
};

export const updateTrigger = async (triggerId: string, body: TriggerUpdate) => {
  const { data, error } = await sdk.updateTriggerV1TriggersTriggerIdPut({
    client: serverClient,
    path: { trigger_id: triggerId },
    body,
  });
  return { data, error };
};

export const deleteTrigger = async (triggerId: string) => {
  const result = await sdk.deleteTriggerV1TriggersTriggerIdDelete({
    client: serverClient,
    path: { trigger_id: triggerId },
  });
  return withStatus(result);
};

export const enableTrigger = async (triggerId: string) => {
  const result = await sdk.enableTriggerV1TriggersTriggerIdEnablePost({
    client: serverClient,
    path: { trigger_id: triggerId },
  });
  return withStatus(result);
};

export const disableTrigger = async (triggerId: string) => {
  const result = await sdk.disableTriggerV1TriggersTriggerIdDisablePost({
    client: serverClient,
    path: { trigger_id: triggerId },
  });
  return withStatus(result);
};

export const runTriggerNow = async (triggerId: string) => {
  const result = await sdk.runTriggerNowV1TriggersTriggerIdRunPost({
    client: serverClient,
    path: { trigger_id: triggerId },
  });
  return withStatus(result);
};

export const getTriggerStatus = async (triggerId: string) => {
  const { data, error } =
    await sdk.getTriggerStatusV1TriggersTriggerIdStatusGet({
      client: serverClient,
      path: { trigger_id: triggerId },
    });
  return { data, error };
};

export const getTriggerExecutions = async (
  triggerId: string,
  params?: {
    page?: number;
    page_size?: number;
  }
) => {
  const { data, error } =
    await sdk.getExecutionHistoryV1TriggersTriggerIdExecutionsGet({
      client: serverClient,
      path: { trigger_id: triggerId },
      query: params,
    });
  return { data, error };
};

export const getTriggerMetrics = async (
  triggerId: string,
  params?: {
    /** Window in hours. Omit for the trigger's whole history. */
    hours?: number;
  }
) => {
  const { data, error } =
    await sdk.getExecutionMetricsV1TriggersTriggerIdMetricsGet({
      client: serverClient,
      path: { trigger_id: triggerId },
      query: params,
    });
  return { data, error };
};

export const getTriggerTimeline = async (triggerId: string) => {
  const { data, error } =
    await sdk.getExecutionTimelineV1TriggersTriggerIdTimelineGet({
      client: serverClient,
      path: { trigger_id: triggerId },
    });
  return { data, error };
};

export const getTriggerCorrelations = async (triggerId: string) => {
  const { data, error } =
    await sdk.getExecutionCorrelationsV1TriggersTriggerIdCorrelationsGet({
      client: serverClient,
      path: { trigger_id: triggerId },
    });
  return { data, error };
};

export const listStreams = async () => {
  const result = await sdk.listStreamsV1StreamsGet({
    client: serverClient,
  });
  return withStatus(result);
};

export const createStream = async (body: StreamCreate) => {
  const result = await sdk.createStreamV1StreamsPost({
    client: serverClient,
    body,
  });
  return withStatus(result);
};

export const deleteStream = async (streamId: string) => {
  const result = await sdk.deleteStreamV1StreamsStreamIdDelete({
    client: serverClient,
    path: { stream_id: streamId },
  });
  return withStatus(result);
};

export const getStream = async (streamId: string) => {
  const result = await sdk.getStreamV1StreamsStreamIdGet({
    client: serverClient,
    path: { stream_id: streamId },
  });
  return withStatus(result);
};

export const listStreamEvents = async (
  streamId: string,
  query: { before?: number; limit?: number }
) => {
  const { data, error } = await sdk.listEventsV1StreamsStreamIdEventsGet({
    client: serverClient,
    path: { stream_id: streamId },
    query,
  });
  return { data, error };
};

export const listWorkspaceEvents = async (
  query: NonNullable<ListWorkspaceEventsV1StreamsEventsGetData["query"]>
) => {
  const result = await sdk.listWorkspaceEventsV1StreamsEventsGet({
    client: serverClient,
    query,
  });
  return withStatus(result);
};

export const getStreamEvent = async (streamId: string, sequence: number) => {
  const result = await sdk.getEventV1StreamsStreamIdEventsSequenceGet({
    client: serverClient,
    path: { stream_id: streamId, sequence },
  });
  return withStatus(result);
};

export const getStreamEventById = async (eventId: string) => {
  const result = await sdk.getEventByIdV1StreamsEventsEventIdGet({
    client: serverClient,
    path: { event_id: eventId },
  });
  return withStatus(result);
};

export const listStreamSubscriptions = async (streamId: string) => {
  const { data, error } =
    await sdk.listSubscriptionsV1StreamsStreamIdSubscriptionsGet({
      client: serverClient,
      path: { stream_id: streamId },
    });
  return { data, error };
};

export const listStreamSources = async (streamId: string) => {
  const { data, error } = await sdk.listSourcesV1StreamsStreamIdSourcesGet({
    client: serverClient,
    path: { stream_id: streamId },
  });
  return { data, error };
};

export const listStreamSourceTypes = async () => {
  const result = await sdk.listSourceTypesV1StreamsSourceTypesGet({
    client: serverClient,
  });
  return withStatus(result);
};

export const createStreamSource = async (
  streamId: string,
  body: SourceCreate
) => {
  const { data, error } = await sdk.addSourceV1StreamsStreamIdSourcesPost({
    client: serverClient,
    path: { stream_id: streamId },
    body,
  });
  return { data, error };
};

export const updateStreamSource = async (
  streamId: string,
  sourceId: string,
  body: SourceUpdate
) => {
  const { data, error } =
    await sdk.patchSourceV1StreamsStreamIdSourcesSourceIdPatch({
      client: serverClient,
      path: { stream_id: streamId, source_id: sourceId },
      body,
    });
  return { data, error };
};

export const deleteStreamSource = async (
  streamId: string,
  sourceId: string
) => {
  const { error } =
    await sdk.deleteSourceV1StreamsStreamIdSourcesSourceIdDelete({
      client: serverClient,
      path: { stream_id: streamId, source_id: sourceId },
    });
  return { error };
};

// Consent for this API's authorization server: the signed-in user reads and
// decides a client's request; the API picks the grant.
export const getOAuthConsent = async (challenge: string) => {
  const { data, error } = await sdk.oauthConsentV1OauthConsentGet({
    client: serverClient,
    query: { challenge },
  });
  return { data, error };
};

export const decideOAuthConsent = async (body: OAuthConsentDecision) => {
  const { data, error } = await sdk.oauthConsentDecideV1OauthConsentPost({
    client: serverClient,
    body,
  });
  return { data, error };
};

// Listing workspaces deliberately lives outside this client — see
// getWorkspaceContext(), which must not send X-AgentArea-Workspace.
export const createWorkspace = async (name: string) => {
  const { data, error } = await sdk.createWorkspaceV1WorkspacesPost({
    client: serverClient,
    body: { name },
  });
  return { data, error };
};

/** The archived workspaces the caller may restore. */
export const listArchivedWorkspaces = async () => {
  const result = await sdk.listWorkspacesV1WorkspacesGet({
    client: serverClient,
    query: { archived: true },
  });
  return withStatus(result);
};

/** Archives the page's workspace. */
export const archiveWorkspace = async () => {
  const result = await sdk.archiveWorkspaceV1WorkspacesWorkspaceArchivePost({
    client: serverClient,
  });
  return withStatus(result);
};

/**
 * Restores the workspace `slug` names. An archived workspace has no page, so
 * its slug goes into the URL instead of the page's.
 */
export const restoreWorkspace = async (slug: string) => {
  const result = await serverClient.post<
    RestoreWorkspaceV1WorkspacesWorkspaceRestorePostResponses,
    RestoreWorkspaceV1WorkspacesWorkspaceRestorePostErrors
  >({ url: `/v1/workspaces/${encodeURIComponent(slug)}/restore` });
  return withStatus(result);
};

export const uploadWorkspaceLogo = async (file: File) => {
  const result = await sdk.uploadWorkspaceLogoV1LogoPut({
    client: serverClient,
    body: { file },
  });
  return withStatus(result);
};

export const deleteWorkspaceLogo = async () => {
  const result = await sdk.deleteWorkspaceLogoV1LogoDelete({
    client: serverClient,
  });
  return withStatus(result);
};

export const listWorkspaceMembers = async () => {
  const { data, error } = await sdk.listMembersV1MembersGet({
    client: serverClient,
  });
  return { data, error };
};

export type MemberRemovalWork =
  RemoveMemberV1MembersUserIdDeleteData["query"]["work"];

export const removeWorkspaceMember = async (
  userId: string,
  work: MemberRemovalWork
) => {
  const result = await sdk.removeMemberV1MembersUserIdDelete({
    client: serverClient,
    path: { user_id: userId },
    query: { work },
  });
  return withStatus(result);
};

/** What removing the member keeps running or stops: counts of what they own here. */
export const getMemberWork = async (userId: string) => {
  const { data, error } = await sdk.memberWorkV1MembersUserIdWorkGet({
    client: serverClient,
    path: { user_id: userId },
  });
  return { data, error };
};

export const listWorkspaceInvitations = async () => {
  const result = await sdk.listInvitationsV1InvitationsGet({
    client: serverClient,
  });
  // Pending invitations are admin-only; the caller needs the status to tell
  // "you may not see these" from "the call failed".
  return withStatus(result);
};

export const createWorkspaceInvitation = async (body: CreateInvitationBody) => {
  const result = await sdk.createInvitationV1InvitationsPost({
    client: serverClient,
    body,
  });
  return withStatus(result);
};

export const revokeWorkspaceInvitation = async (invitationId: string) => {
  const result = await sdk.revokeInvitationV1InvitationsInvitationIdDelete({
    client: serverClient,
    path: { invitation_id: invitationId },
  });
  return withStatus(result);
};

export const previewWorkspaceInvitation = async (token: string) => {
  const result = await sdk.previewInvitationV1InvitationsPreviewPost({
    client: serverClient,
    body: { token },
  });
  return withStatus(result);
};

export const acceptWorkspaceInvitation = async (token: string) => {
  const result = await sdk.acceptInvitationV1InvitationsAcceptPost({
    client: serverClient,
    body: { token },
  });
  return withStatus(result);
};

/** Lists a connection's tools again, from its server or its API's spec. */
export const discoverConnectionTools = async (connectionId: string) => {
  const result =
    await sdk.discoverConnectionToolsV1ConnectionsConnectionIdDiscoverToolsPost(
      { client: serverClient, path: { connection_id: connectionId } }
    );
  return withStatus(result);
};

export const listSkillMembers = async (skillId: string) => {
  const { data, error } = await sdk.listSkillMembersV1SkillsSkillIdMembersGet({
    client: serverClient,
    path: { skill_id: skillId },
  });
  if (error || !data) {
    return { data: [], error };
  }
  const { data: skills, error: skillsError } = await listSkills();
  if (skillsError) {
    return { data: [], error: skillsError };
  }
  const skillsById = new Map(skills.map((skill) => [skill.id, skill]));
  return {
    data: data
      .map((member) => skillsById.get(member.child_skill_id))
      .filter((skill): skill is SkillResponse => Boolean(skill)),
    error: null,
  };
};

export const addSkillMember = async (skillId: string, childSkillId: string) => {
  const { data, error } = await sdk.addSkillMemberV1SkillsSkillIdMembersPost({
    client: serverClient,
    path: { skill_id: skillId },
    body: { child_skill_id: childSkillId },
  });
  return { data, error };
};

export const removeSkillMember = async (
  skillId: string,
  childSkillId: string
) => {
  const { data, error } =
    await sdk.removeSkillMemberV1SkillsSkillIdMembersChildSkillIdDelete({
      client: serverClient,
      path: { skill_id: skillId, child_skill_id: childSkillId },
    });
  return { data, error };
};

export const flattenSkill = async (skillId: string) => {
  const { data, error } =
    await sdk.flattenSkillMembersV1SkillsSkillIdFlattenGet({
      client: serverClient,
      path: { skill_id: skillId },
    });
  return { data, error };
};

export const getNetworkTopology = async () => {
  const { data, error } = await sdk.getNetworkTopologyV1NetworkTopologyGet({
    client: serverClient,
  });
  return { data, error };
};

/** The caller's API connections, read from the one connections list. */
export const listOpenAPIConnections = async () => {
  const { data, error } = await listConnections("openapi");
  return {
    data: data?.flatMap((item) => readOpenApiConnection(item) ?? []),
    error,
  };
};

export const getCatalogConnectForm = async (itemId: string) => {
  const result =
    await sdk.getCatalogConnectFormV1ConnectionsOpenapiFromCatalogCatalogItemIdGet(
      { client: serverClient, path: { catalog_item_id: itemId } }
    );
  return withStatus(result);
};

export const connectCatalogApi = async (
  itemId: string,
  body: CatalogConnectRequest
) => {
  const result =
    await sdk.connectCatalogApiV1ConnectionsOpenapiFromCatalogCatalogItemIdPost(
      {
        client: serverClient,
        path: { catalog_item_id: itemId },
        body,
      }
    );
  return withStatus(result);
};

export const previewOpenAPISpec = async (body: {
  spec_url?: string;
  spec_content?: Record<string, unknown>;
}) => {
  const { data, error } =
    await sdk.previewOpenapiSpecV1ConnectionsOpenapiPreviewSpecPost({
      client: serverClient,
      body,
    });
  return { data, error };
};

export const listProjects = async () => {
  const { data, error } = await sdk.listProjectsV1ProjectsGet({
    client: serverClient,
  });
  return { data, error };
};

export const getProject = async (projectId: string) => {
  const result = await sdk.getProjectV1ProjectsProjectIdGet({
    client: serverClient,
    path: { project_id: projectId },
  });
  return withStatus(result);
};

export const listFolderPermissions = async (projectId: string) => {
  const result =
    await sdk.listFolderPermissionsV1ProjectsProjectIdPermissionsGet({
      client: serverClient,
      path: { project_id: projectId },
    });
  return withStatus(result);
};

export const grantFolderPermission = async (
  projectId: string,
  body: FolderPermissionCreate
) => {
  const result =
    await sdk.grantFolderPermissionV1ProjectsProjectIdPermissionsPost({
      client: serverClient,
      path: { project_id: projectId },
      body,
    });
  return withStatus(result);
};

export const updateFolderPermission = async (
  projectId: string,
  permissionId: string,
  body: FolderPermissionUpdate
) => {
  const result =
    await sdk.updateFolderPermissionV1ProjectsProjectIdPermissionsPermissionIdPatch(
      {
        client: serverClient,
        path: { project_id: projectId, permission_id: permissionId },
        body,
      }
    );
  return withStatus(result);
};

export const revokeFolderPermission = async (
  projectId: string,
  permissionId: string
) => {
  const result =
    await sdk.revokeFolderPermissionV1ProjectsProjectIdPermissionsPermissionIdDelete(
      {
        client: serverClient,
        path: { project_id: projectId, permission_id: permissionId },
      }
    );
  return withStatus(result);
};

export const getFolderLink = async (projectId: string) => {
  const result = await sdk.getFolderLinkV1ProjectsProjectIdLinkGet({
    client: serverClient,
    path: { project_id: projectId },
  });
  return withStatus(result);
};

export const setFolderLink = async (projectId: string, body: FolderLinkSet) => {
  const result = await sdk.setFolderLinkV1ProjectsProjectIdLinkPut({
    client: serverClient,
    path: { project_id: projectId },
    body,
  });
  return withStatus(result);
};

export const revokeFolderLink = async (projectId: string) => {
  const result = await sdk.revokeFolderLinkV1ProjectsProjectIdLinkDelete({
    client: serverClient,
    path: { project_id: projectId },
  });
  return withStatus(result);
};

// A folder link joined from the consent screen of an agent's sign-in.
export const previewFolderLink = async (token: string) => {
  const { data, error } = await sdk.previewFolderLinkV1FolderLinksTokenGet({
    client: serverClient,
    path: { token },
  });
  return { data, error };
};

export const joinFolderLink = async (token: string) => {
  const { data, error } = await sdk.joinFolderLinkV1FolderLinksTokenJoinPost({
    client: serverClient,
    path: { token },
  });
  return { data, error };
};

export const shareAppIntoFolder = async (
  projectId: string,
  instanceId: string,
  shared: boolean
) => {
  const options = {
    client: serverClient,
    path: { project_id: projectId, connection_id: instanceId },
  };
  const result = shared
    ? await sdk.shareConnectionIntoProjectV1ProjectsProjectIdSharesConnectionsConnectionIdPut(
        options
      )
    : await sdk.unshareConnectionFromProjectV1ProjectsProjectIdSharesConnectionsConnectionIdDelete(
        options
      );
  return withStatus(result);
};

export const getFolderApp = async (projectId: string, instanceId: string) => {
  const result = await sdk.getProjectAppV1ProjectsProjectIdAppsInstanceIdGet({
    client: serverClient,
    path: { project_id: projectId, instance_id: instanceId },
  });
  return withStatus(result);
};

export const createProject = async (project: ProjectCreate) => {
  const { data, error } = await sdk.createProjectV1ProjectsPost({
    client: serverClient,
    body: project,
  });
  return { data, error };
};

export const updateProject = async (
  projectId: string,
  project: ProjectUpdate
) => {
  const { data, error } = await sdk.updateProjectV1ProjectsProjectIdPatch({
    client: serverClient,
    path: { project_id: projectId },
    body: project,
  });
  return { data, error };
};

export const deleteProject = async (projectId: string) => {
  const result = await sdk.deleteProjectV1ProjectsProjectIdDelete({
    client: serverClient,
    path: { project_id: projectId },
  });
  return withStatus(result);
};

export const addSkillToProject = async (projectId: string, skillId: string) => {
  const { data, error } =
    await sdk.addSkillToProjectV1ProjectsProjectIdSkillsPost({
      client: serverClient,
      path: { project_id: projectId },
      body: { id: skillId },
    });
  return { data, error };
};

export const removeSkillFromProject = async (
  projectId: string,
  skillId: string
) => {
  const { data, error } =
    await sdk.removeSkillFromProjectV1ProjectsProjectIdSkillsSkillIdDelete({
      client: serverClient,
      path: { project_id: projectId, skill_id: skillId },
    });
  return { data, error };
};

export const addAgentToProject = async (projectId: string, agentId: string) => {
  const { data, error } =
    await sdk.addAgentToProjectV1ProjectsProjectIdAgentsPost({
      client: serverClient,
      path: { project_id: projectId },
      body: { id: agentId },
    });
  return { data, error };
};

export const removeAgentFromProject = async (
  projectId: string,
  agentId: string
) => {
  const { data, error } =
    await sdk.removeAgentFromProjectV1ProjectsProjectIdAgentsAgentIdDelete({
      client: serverClient,
      path: { project_id: projectId, agent_id: agentId },
    });
  return { data, error };
};

/** Link a connection of either kind into a folder (ADR-0071). */
export const addConnectionToProject = async (
  projectId: string,
  connectionId: string
) => {
  const { data, error } =
    await sdk.addConnectionToProjectV1ProjectsProjectIdConnectionsPost({
      client: serverClient,
      path: { project_id: projectId },
      body: { id: connectionId },
    });
  return { data, error };
};

export const removeConnectionFromProject = async (
  projectId: string,
  connectionId: string
) => {
  const { data, error } =
    await sdk.removeConnectionFromProjectV1ProjectsProjectIdConnectionsConnectionIdDelete(
      {
        client: serverClient,
        path: { project_id: projectId, connection_id: connectionId },
      }
    );
  return { data, error };
};

export const listClients = async () => {
  const result = await sdk.listClientsV1ClientsGet({
    client: serverClient,
  });
  return withStatus(result);
};

/** The agent a task given to this Codex or Claude Code client itself runs as; made on first use. */
export const getHarnessAgent = async (clientId: string) => {
  const result = await sdk.harnessAgentV1ClientsClientIdAgentPost({
    client: serverClient,
    path: { client_id: clientId },
  });
  return withStatus(result);
};

export const getClient = async (clientId: string) => {
  const result = await sdk.getClientV1ClientsClientIdGet({
    client: serverClient,
    path: { client_id: clientId },
  });
  return withStatus(result);
};

export const createClient = async (payload: {
  name: string;
  description?: string | null;
  kind?: string;
}) => {
  const { data, error } = await sdk.createClientV1ClientsPost({
    client: serverClient,
    body: payload,
  });
  return { data, error };
};

export const updateClient = async (clientId: string, payload: ClientUpdate) => {
  const { data, error } = await sdk.updateClientV1ClientsClientIdPatch({
    client: serverClient,
    path: { client_id: clientId },
    body: payload,
  });
  return { data, error };
};

/** Binds the client's turns to one of the workspace's machines; null unbinds it. */
export const setClientDataplane = async (
  clientId: string,
  dataplaneId: string | null
) => {
  const result = await sdk.putClientDataplaneV1ClientsClientIdDataplanePut({
    client: serverClient,
    path: { client_id: clientId },
    body: { dataplane_id: dataplaneId },
  });
  return withStatus(result);
};

export const deleteClient = async (clientId: string) => {
  const result = await sdk.deleteClientV1ClientsClientIdDelete({
    client: serverClient,
    path: { client_id: clientId },
  });
  return withStatus(result);
};

export const addSkillToClient = async (clientId: string, skillId: string) => {
  const { data, error } = await sdk.addSkillToClientV1ClientsClientIdSkillsPost(
    {
      client: serverClient,
      path: { client_id: clientId },
      body: { id: skillId },
    }
  );
  return { data, error };
};

export const removeSkillFromClient = async (
  clientId: string,
  skillId: string
) => {
  const { data, error } =
    await sdk.removeSkillFromClientV1ClientsClientIdSkillsSkillIdDelete({
      client: serverClient,
      path: { client_id: clientId, skill_id: skillId },
    });
  return { data, error };
};

/**
 * Attach a connection of either kind to a client, or change how an attached
 * one is served; null allowed tools serves all of them (ADR-0071).
 */
export const addConnectionToClient = async (
  clientId: string,
  connectionId: string,
  namespacePrefix?: string | null,
  allowedTools?: string[] | null
) => {
  const { data, error } =
    await sdk.addConnectionToClientV1ClientsClientIdConnectionsPost({
      client: serverClient,
      path: { client_id: clientId },
      body: {
        id: connectionId,
        namespace_prefix: namespacePrefix ?? null,
        allowed_tools: allowedTools ?? null,
      },
    });
  return { data, error };
};

export const removeConnectionFromClient = async (
  clientId: string,
  connectionId: string
) => {
  const { data, error } =
    await sdk.removeConnectionFromClientV1ClientsClientIdConnectionsConnectionIdDelete(
      {
        client: serverClient,
        path: { client_id: clientId, connection_id: connectionId },
      }
    );
  return { data, error };
};

export const listClientPlatformToolsets = async () => {
  const { data, error } =
    await sdk.listPlatformToolsetsV1ClientsPlatformToolsetsGet({
      client: serverClient,
    });
  return { data, error };
};

export const addPlatformToolsetToClient = async (
  clientId: string,
  toolset: string,
  disabledMethods: string[] | null
) => {
  const { data, error } =
    await sdk.addPlatformToolsetToClientV1ClientsClientIdPlatformToolsetsPost({
      client: serverClient,
      path: { client_id: clientId },
      body: { name: toolset, disabled_methods: disabledMethods },
    });
  return { data, error };
};

export const removePlatformToolsetFromClient = async (
  clientId: string,
  toolset: string
) => {
  const { data, error } =
    await sdk.removePlatformToolsetFromClientV1ClientsClientIdPlatformToolsetsToolsetDelete(
      {
        client: serverClient,
        path: { client_id: clientId, toolset },
      }
    );
  return { data, error };
};

export const listProjectFiles = async (projectId: string) => {
  const { data, error } = await sdk.listProjectFilesV1ProjectsProjectIdFilesGet(
    { client: serverClient, path: { project_id: projectId } }
  );
  return { data, error };
};

export const createProjectDirectory = async (
  projectId: string,
  body: CreateProjectDirectoryRequest
) => {
  const { data, error } =
    await sdk.createProjectDirectoryV1ProjectsProjectIdFilesDirectoriesPost({
      client: serverClient,
      path: { project_id: projectId },
      body,
    });
  return { data, error };
};

export const downloadProjectFile = async (
  projectId: string,
  filePath: string
) => {
  const { data, error } =
    await sdk.downloadProjectFileV1ProjectsProjectIdFilesFilePathGet({
      client: serverClient,
      path: { project_id: projectId, file_path: filePath },
    });
  return { data, error };
};

export const deleteProjectFile = async (
  projectId: string,
  filePath: string
) => {
  const { data, error } =
    await sdk.deleteProjectFileV1ProjectsProjectIdFilesFilePathDelete({
      client: serverClient,
      path: { project_id: projectId, file_path: filePath },
    });
  return { data, error };
};

export const planProjectUploads = async (
  projectId: string,
  body: UploadPlanRequest
) => {
  const result =
    await sdk.planProjectUploadsV1ProjectsProjectIdFilesUploadUrlsPost({
      client: serverClient,
      path: { project_id: projectId },
      body,
    });
  return withStatus(result);
};

export const listWorkspaceFiles = async () => {
  const { data, error } = await sdk.listWorkspaceFilesV1FilesGet({
    client: serverClient,
  });
  return { data, error };
};

export const createWorkspaceDirectory = async (
  body: CreateWorkspaceDirectoryRequest
) => {
  const { data, error } =
    await sdk.createWorkspaceDirectoryV1FilesDirectoriesPost({
      client: serverClient,
      body,
    });
  return { data, error };
};

export const planWorkspaceUploads = async (body: UploadPlanRequest) => {
  const result = await sdk.planWorkspaceUploadsV1FilesUploadUrlsPost({
    client: serverClient,
    body,
  });
  return withStatus(result);
};

export const downloadWorkspaceFile = async (filePath: string) => {
  const { data, error } = await sdk.downloadWorkspaceFileV1FilesFilePathGet({
    client: serverClient,
    path: { file_path: filePath },
  });
  return { data, error };
};

/** The text of a workspace file. */
export const readWorkspaceFileText = async (filePath: string) => {
  const result = await sdk.streamWorkspaceFileV1FilesDownloadFilePathGet({
    client: serverClient,
    path: { file_path: filePath },
    parseAs: "text",
  });
  return withStatus({ ...result, data: result.data as string | undefined });
};

export const workspaceFileHistory = async (filePath: string) => {
  const result = await sdk.workspaceFileHistoryV1FilesHistoryGet({
    client: serverClient,
    query: { path: filePath },
  });
  return withStatus(result);
};

export const restoreWorkspaceFile = async (previousPath: string) => {
  const result = await sdk.restoreWorkspaceFileV1FilesRestoreFilePathPost({
    client: serverClient,
    path: { file_path: previousPath },
  });
  return withStatus(result);
};

export const getAgentWallet = async (agentId: string) => {
  const result = await sdk.getWalletV1AgentsAgentIdWalletGet({
    client: serverClient,
    path: { agent_id: agentId },
  });
  return withStatus(result);
};

export const createAgentWallet = async (
  agentId: string,
  body: CreateWalletRequest
) => {
  const { data, error } = await sdk.createWalletV1AgentsAgentIdWalletPost({
    client: serverClient,
    path: { agent_id: agentId },
    body,
  });
  return { data, error };
};

export const updateAgentWallet = async (
  agentId: string,
  body: UpdateWalletRequest
) => {
  const { data, error } = await sdk.updateWalletV1AgentsAgentIdWalletPut({
    client: serverClient,
    path: { agent_id: agentId },
    body,
  });
  return { data, error };
};

export const deleteAgentWallet = async (agentId: string) => {
  const { data, error } = await sdk.deleteWalletV1AgentsAgentIdWalletDelete({
    client: serverClient,
    path: { agent_id: agentId },
  });
  return { data, error };
};

export const getAgentWalletBalance = async (agentId: string) => {
  const { data, error } =
    await sdk.getWalletBalanceV1AgentsAgentIdWalletBalanceGet({
      client: serverClient,
      path: { agent_id: agentId },
    });
  return { data, error };
};

export const getAgentWalletPayments = async (
  agentId: string,
  params?: {
    protocol?: string;
    status?: string;
    page?: number;
    page_size?: number;
  }
) => {
  const result = await sdk.getPaymentHistoryV1AgentsAgentIdWalletPaymentsGet({
    client: serverClient,
    path: { agent_id: agentId },
    query: params,
  });
  return withStatus(result);
};

export const fundAgentWallet = async (
  agentId: string,
  body: FundWalletRequest
) => {
  const { data, error } = await sdk.fundWalletV1AgentsAgentIdWalletFundPost({
    client: serverClient,
    path: { agent_id: agentId },
    body,
  });
  return { data, error };
};

export const getAllTasks = async (
  query?: GetAllTasksV1TasksGetData["query"]
) => {
  const { data, error } = await sdk.getAllTasksV1TasksGet({
    client: serverClient,
    query,
  });
  return { data, error };
};

export const getInbox = async (
  params?: GetInboxItemsV1InboxGetData["query"]
) => {
  const result = await sdk.getInboxItemsV1InboxGet({
    client: serverClient,
    query: params,
  });
  return withStatus(result);
};

/** What waits on the caller in every workspace they read; callable outside any workspace. */
export const getMyInbox = async (
  query?: ListMyInboxV1MeInboxGetData["query"]
) => {
  const result = await sdk.listMyInboxV1MeInboxGet({
    client: serverClient,
    query,
  });
  return withStatus(result);
};

/** The newest tasks across every workspace the caller reads; callable outside any workspace. */
export const getMyTasks = async (
  query?: ListMyTasksV1MeTasksGetData["query"]
) => {
  const result = await sdk.listMyTasksV1MeTasksGet({
    client: serverClient,
    query,
  });
  return withStatus(result);
};

export const getTask = async (taskId: string) => {
  const result = await sdk.getTaskByIdV1TasksTaskIdGet({
    client: serverClient,
    path: { task_id: taskId },
  });
  return withStatus(result);
};

export const getTaskCost = async (agentId: string, taskId: string) => {
  const result = await sdk.getTaskCostV1AgentsAgentIdTasksTaskIdCostGet({
    client: serverClient,
    path: { agent_id: agentId, task_id: taskId },
  });
  return withStatus(result);
};

export const listPolicies = async (
  params?: ListPolicyRulesV1PoliciesGetData["query"]
) => {
  const result = await sdk.listPolicyRulesV1PoliciesGet({
    client: serverClient,
    query: params,
  });
  return withStatus(result);
};

/** Every readable connection's tools, each with its effective policy. */
export const listConnectionsToolPolicies = async () => {
  const result =
    await sdk.listConnectionsToolPoliciesV1ConnectionsToolPoliciesGet({
      client: serverClient,
    });
  return withStatus(result);
};

/** One connection's tools, either kind, each with its effective policy. */
export const getConnectionToolPolicies = async (connectionId: string) => {
  const result =
    await sdk.getConnectionToolPoliciesV1ConnectionsConnectionIdToolPoliciesGet(
      {
        client: serverClient,
        path: { connection_id: connectionId },
      }
    );
  return withStatus(result);
};

export const createPolicy = async (body: PolicyRuleCreateRequest) => {
  const { data, error } = await sdk.createPolicyRuleV1PoliciesPost({
    client: serverClient,
    body,
  });
  return { data, error };
};

export const updatePolicy = async (
  id: string,
  body: PolicyRuleUpdateRequest
) => {
  const { data, error } = await sdk.updatePolicyRuleV1PoliciesRuleIdPatch({
    client: serverClient,
    path: { rule_id: id },
    body,
  });
  return { data, error };
};

export const deletePolicy = async (id: string) => {
  const { data, error } = await sdk.deletePolicyRuleV1PoliciesRuleIdDelete({
    client: serverClient,
    path: { rule_id: id },
  });
  return { data, error };
};

export const previewEffectivePolicy = async (body?: {
  agent_id?: string;
  task_policy?: Record<string, unknown>;
}) => {
  const result =
    await sdk.previewEffectivePolicyV1GovernanceEffectivePolicyPreviewPost({
      client: serverClient,
      body: body ?? {},
    });
  return withStatus(result);
};

export const listAccessControlRelationships = async (
  params?: ListRelationshipsV1AccessControlRelationshipsGetData["query"]
) => {
  const { data, error } =
    await sdk.listRelationshipsV1AccessControlRelationshipsGet({
      client: serverClient,
      query: params,
    });
  return { data, error };
};

export const listSkillCollections = async () => {
  const { data, error } = await sdk.listCollectionsV1SkillCollectionsGet({
    client: serverClient,
  });
  return { data, error };
};

export const listAuditLogs = async (params?: {
  action?: string;
  actor_id?: string;
  resource_type?: string;
  resource_id?: string;
  since?: string;
  until?: string;
  cursor?: string;
  limit?: number;
}) => {
  const result = await sdk.listAuditLogsV1AuditLogsGet({
    client: serverClient,
    query: params,
  });
  return withStatus(result);
};

// Convenience helpers built on top of the generated API
// Uses the global /v1/tasks/ endpoint which returns total_cost and agent_name
export const listProviderConfigsWithModelInstances = async (params?: {
  provider_spec_id?: string;
  is_active?: boolean;
}) => {
  const [providersResponse, configsResponse] = await Promise.all([
    listProviderSpecsWithModels(),
    listProviderConfigs(params),
  ]);
  if (configsResponse.error || !configsResponse.data) {
    return { configs: configsResponse, specs: providersResponse };
  }
  const configs = (configsResponse.data ?? []) as ProviderConfigResponse[];
  const specsWithModels = (providersResponse.data ??
    []) as ProviderSpecWithModelsResponse[];
  const specsById: Record<string, ProviderSpecWithModelsResponse> =
    Object.fromEntries(specsWithModels.map((s) => [s.id, s]));
  const configsWithModels = configs.map((config) => ({
    ...config,
    models_list: (config.model_instance_ids ?? [])
      .map((modelSpecId) => {
        const providerSpec = specsById[config.provider_spec_id];
        if (!providerSpec) return null;
        return providerSpec.models.find((m) => m.id === modelSpecId) || null;
      })
      .filter(Boolean),
  }));

  return {
    configs: { data: configsWithModels, error: null },
    specs: providersResponse,
  };
};

// Catalog page fetch (server-side, SSR for /explore).
//
// One ordered, filtered, paged query across every active registry of a type.
// The previous shape -- request the same limit/offset from each registry and
// concatenate -- could not be made correct: a single offset has no meaning over
// the concatenation, so every page past the first skipped a slice of each
// registry, and "is there more" was guessed from the merged page length.
//
// `total` and the facets describe the whole filtered catalog, not this page,
// so the caller can tell "nothing matched here yet" apart from "that's all".
export const browseCatalog = async (params: {
  registryType: string;
  q?: string;
  category?: string;
  /** Connections only; mirrors CatalogProtocol on the backend. */
  protocol?: "mcp" | "api";
  /** MCP connections only; mirrors CatalogHosting on the backend. */
  hosting?: "vendor" | "agentarea";
  /** Connections only; mirrors CatalogPricing on the backend. */
  pricing?: "paid" | "own_key" | "free";
  sort?: string;
  limit: number;
  offset: number;
}) => {
  const { data, error, response } =
    await sdk.browseCatalogV1RegistriesCatalogBrowseGet({
      client: serverClient,
      query: {
        registry_type: params.registryType,
        q: params.q || undefined,
        category: params.category || undefined,
        protocol: params.protocol || undefined,
        hosting: params.hosting || undefined,
        pricing: params.pricing || undefined,
        sort: params.sort || undefined,
        limit: params.limit,
        offset: params.offset,
      },
    });
  if (error || !data) {
    return {
      items: [],
      total: 0,
      categories: [],
      protocols: [],
      hostings: [],
      pricings: [],
      error: error ?? "Failed to load catalog",
      status: response?.status,
    };
  }
  return {
    items: data.items,
    total: data.total,
    categories: data.categories,
    protocols: data.protocols,
    hostings: data.hostings ?? [],
    pricings: data.pricings ?? [],
    error: null,
    status: response?.status,
  };
};

export const getProvidersAndConfigs = async () => {
  const [{ data: specs }, { data: configs }] = await Promise.all([
    listProviderSpecs(),
    listProviderConfigs(),
  ]);

  return {
    data: { providerSpecs: specs || [], providerConfigs: configs || [] },
    error: null,
  };
};

export type Agent = AgentResponse;
export type MCPServer = McpServerResponse;
export type MCPServerInstance = McpServerInstanceResponse;
export type ProviderSpec = ProviderSpecResponse;
export type ProviderSpecWithModels = ProviderSpecWithModelsResponse;
export type ProviderConfig = ProviderConfigResponse;
export type ModelSpec = AgentareaApiApiV1ModelSpecsModelSpecResponse;
export type ModelInstance = ModelInstanceResponse;
export type ChatAgent = AgentResponse;
export type ChatResponse = { task_id: string; status: string };
export type ConversationResponse = unknown;
export type Principal = PrincipalResponse;
export type TaskResponse = ApiTaskResponse;
export type TaskWithAgent = ApiTaskResponse & {
  // null when the task's agent no longer resolves — the API does not
  // substitute a placeholder name.
  agent_name?: string | null;
  agent_description?: string | null;
  // Set by the /v1/inbox endpoint for waiting_for_approval tasks so the inbox can
  // approve/reject the pending escalation inline.
  escalation_id?: string | null;
  escalation_tool_name?: string | null;
};

export type Skill = SkillResponse;
export type SkillContent = SkillContentResponse;
export type SkillFile = SkillFileResponse;
export type { SkillCreateRequest, SkillUpdateRequest };

export type Project = ProjectResponse;
export type FolderPermission = FolderPermissionResponse;
export type FolderLink = FolderLinkResponse;

export type WorkspaceMember = MemberResponse;
export type MemberWork = MemberWorkResponse;
export type WorkspaceInvitation = InvitationResponse;
export type WorkspaceInvitationCreated = InvitationCreatedResponse;
export type WorkspaceInvitationPreview = InvitationPreviewResponse;

// --- Workspace secrets -----------------------------------------------------
// Values only ever travel inwards: no endpoint here returns one, so nothing
// below can read a secret back out.

export const listSecrets = async () => {
  const result = await sdk.listSecretsV1SecretsGet({
    client: serverClient,
  });
  return withStatus(result);
};

export const createSecret = async (body: {
  name: string;
  value: string;
  description?: string | null;
}) => {
  const { data, error } = await sdk.createSecretV1SecretsPost({
    client: serverClient,
    body,
  });
  return { data, error };
};

export const rotateSecret = async (secretId: string, value: string) => {
  const { data, error } = await sdk.rotateSecretV1SecretsSecretIdValuePut({
    client: serverClient,
    path: { secret_id: secretId },
    body: { value },
  });
  return { data, error };
};

export const deleteSecret = async (secretId: string) => {
  const { data, error } = await sdk.deleteSecretV1SecretsSecretIdDelete({
    client: serverClient,
    path: { secret_id: secretId },
  });
  return { data, error };
};

export const getNetworkPeopleAccess = async () => {
  const result = await sdk.getNetworkPeopleAccessV1NetworkPeopleAccessGet({
    client: serverClient,
  });
  return withStatus(result);
};

// The bundle YAML is served as text/plain, so the generated client returns it
// as a string. Admin-only: a member gets 403.
export const exportWorkspaceConfig = async () => {
  const result = await sdk.exportWorkspaceConfigV1ExportGet({
    client: serverClient,
  });
  return withStatus(result);
};

// Messenger accounts linked to the caller. They belong to the person, so these
// calls carry no workspace.
export const listExternalIdentities = async () => {
  const result = await sdk.listExternalIdentitiesV1MeExternalIdentitiesGet({
    client: serverClient,
  });
  return withStatus(result);
};

export const startTelegramLink = async (bot: string) => {
  const result =
    await sdk.startTelegramLinkV1MeExternalIdentitiesTelegramLinkPost({
      client: serverClient,
      body: { bot },
    });
  return withStatus(result);
};

// A code a bot handed an unlinked sender of provider: what it links, then linking it.
export const previewLinkOffer = async (provider: string, code: string) => {
  const result =
    await sdk.previewLinkOfferV1MeExternalIdentitiesProviderOfferPreviewPost({
      client: serverClient,
      path: { provider },
      body: { code },
    });
  return withStatus(result);
};

export const acceptLinkOffer = async (provider: string, code: string) => {
  const result =
    await sdk.acceptLinkOfferV1MeExternalIdentitiesProviderOfferAcceptPost({
      client: serverClient,
      path: { provider },
      body: { code },
    });
  return withStatus(result);
};

export const unlinkExternalIdentity = async (identityId: string) => {
  const { data, error } =
    await sdk.unlinkExternalIdentityV1MeExternalIdentitiesIdentityIdDelete({
      client: serverClient,
      path: { identity_id: identityId },
    });
  return { data, error };
};

export const getAnalyticsConfig = async () => {
  const result = await sdk.getAnalyticsV1AnalyticsGet({ client: serverClient });
  return withStatus(result);
};

export const listTaskDefinitions = async (query?: {
  agent_id?: string;
  limit?: number;
}) => {
  const result = await sdk.listTaskDefinitionsV1TaskDefinitionsGet({
    client: serverClient,
    query,
  });
  return withStatus(result);
};

export const runTaskDefinition = async (definitionId: string) => {
  const result =
    await sdk.runTaskDefinitionV1TaskDefinitionsDefinitionIdRunPost({
      client: serverClient,
      path: { definition_id: definitionId },
      body: {},
    });
  return withStatus(result);
};
