"use server";

import { revalidatePath } from "next/cache";
import type { ZodError } from "zod";
import type {
  CatalogConnectRequest,
  ConnectionResponse,
  ContinueTaskPayload,
  CreateProjectDirectoryRequest,
  CreateWalletRequest,
  CreateWorkspaceDirectoryRequest,
  McpServerInstanceCreate,
  McpServerInstanceUpdate,
  ModelInstanceBulkCreateRequest,
  ModelKind,
  ModelSpecCreate,
  OAuthAuthorizeRequest,
  OAuthInstallation,
  OAuthInstallationBinding,
  OAuthInstallationBindingRequest,
  OAuthInstallationRepository,
  OAuthPreflightResponse,
  PaginatedResponseSkillResponse,
  ProjectCreate,
  ProjectUpdate,
  ProviderConfigCreate,
  ProviderConfigUpdate,
  SecretResponse,
  SkillResponse,
  TriggerResponse,
  TriggerType,
  UpdateWalletRequest,
  UploadPlanEntry,
} from "@/api/client/types.gen";
import {
  zCatalogConnectRequest,
  zCreateProjectDirectoryRequest,
  zCreateWorkspaceDirectoryRequest,
  zListSecretsV1SecretsGetResponse,
  zModelSpecCreate,
  zOAuthAuthorizeResponse,
  zOAuthFinishResponse,
  zOAuthInstallationBindingResponse,
  zOAuthInstallationRepositoriesResponse,
  zOAuthInstallationsResponse,
  zOAuthPreflightResponse,
  zProjectCreate,
  zProjectUpdate,
  zProviderConfigCreate,
  zProviderConfigUpdate,
  zUploadPlanRequest,
} from "@/api/client/zod.gen";
import { env } from "@/env";
import {
  addAgentToProject,
  addConnectionToClient,
  addConnectionToProject,
  addPlatformToolsetToClient,
  addSkillMember,
  addSkillToClient,
  addSkillToProject,
  bulkCreateModelInstances,
  cancelAgentTask,
  checkMCPServerInstanceConfiguration,
  completeChatGptSignIn,
  confirmConnectionAccount,
  connectCatalogApi,
  continueAgentTask,
  createAgentWallet,
  createClient,
  createConnectSession,
  createMCPAuthConfig,
  createMCPServerInstance,
  createProject,
  createProjectDirectory,
  createProviderConfig,
  createSkill,
  createWorkspaceDirectory,
  deleteAgentWallet,
  deleteClient,
  deleteConnectionAccount,
  deleteModelInstance,
  deleteProject,
  deleteSkill,
  discoverConnectionTools,
  discoverModels,
  discoverModelsPreview,
  dismissTask,
  downloadProjectFile,
  downloadWorkspaceFile,
  getAgent,
  getAgentTaskStatus,
  getAgentWallet,
  getAgentWalletPayments,
  getInbox,
  getMCPServerInstance,
  getNetworkTopology,
  getPlanUsage,
  getProject,
  getSkill,
  getSkillContent,
  getSkillFile,
  getSkillFiles,
  getTask,
  installAgent,
  installSkill,
  lendConnection,
  listAgents,
  listAgentTasks,
  listClients,
  listConnections,
  listMCPAuthConfigs,
  listMCPServerInstances,
  listMCPServers,
  listMCPServerSpecs,
  listModelInstances,
  listModelSpecsByProvider,
  listOpenAPIConnections,
  listPendingEscalations,
  listPolicies,
  listProjectFiles,
  listProjects,
  listProviderSpecs,
  listProviderSpecsWithModels,
  listSecrets,
  listSkillMembers,
  listSkills,
  listTaskArtifacts,
  listTaskSandboxFiles,
  listTriggers,
  listWorkspaceFiles,
  pauseAgentTask,
  planProjectUploads,
  planWorkspaceUploads,
  previewOpenAPISpec,
  removeAgentFromProject,
  removeConnectionFromClient,
  removeConnectionFromProject,
  removePlatformToolsetFromClient,
  removeSkillFromClient,
  removeSkillFromProject,
  removeSkillMember,
  resolveEscalation,
  resolvePrincipals,
  restoreAgent,
  resumeAgentTask,
  retryAgentTask,
  sendTaskCommand,
  setConnectionAccounts,
  setConnectionSharing,
  startChatGptSignIn,
  submitTaskInput,
  updateAgentWallet,
  updateAllSkills,
  updateInstalledSkill,
  updateMCPServerInstance,
  updateProject,
  updateProviderConfig,
  updateSkill,
  upsertModelSpec,
  restoreWorkspaceFile,
  workspaceFileHistory,
} from "@/lib/api";
import type { TaskResponse } from "@/lib/api";
import {
  getPricingCurrency,
  updateWorkspaceSettings,
} from "@/lib/api-dashboard";
import { apiErrorMessage, formatApiError } from "@/lib/api-errors";
import { getViewerCapabilities } from "@/lib/workspace-context";
import { requestWorkspacePath, workspaceFetch } from "@/lib/workspace-request";

function isUUID(value: string): boolean {
  return /^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i.test(
    value
  );
}

export async function getAgentAction(agentId: string) {
  return await getAgent(agentId);
}

export async function installAgentAction(agentId: string) {
  return await installAgent(agentId);
}

export async function restoreAgentAction(agentId: string) {
  return await restoreAgent(agentId);
}

export async function listModelInstancesAction(params?: {
  provider_config_id?: string;
  model_spec_id?: string;
  is_active?: boolean;
  kind?: ModelKind;
}) {
  return await listModelInstances(params);
}

export async function pauseAgentTaskAction(agentId: string, taskId: string) {
  return await pauseAgentTask(agentId, taskId);
}

export async function resumeAgentTaskAction(agentId: string, taskId: string) {
  return await resumeAgentTask(agentId, taskId);
}

export async function continueAgentTaskAction(
  taskId: string,
  body: ContinueTaskPayload
) {
  return await continueAgentTask(taskId, body);
}

export async function sendTaskCommandAction(
  agentId: string,
  taskId: string,
  payload: { command: string; [key: string]: unknown }
) {
  return await sendTaskCommand(agentId, taskId, payload);
}

export async function cancelAgentTaskAction(agentId: string, taskId: string) {
  return await cancelAgentTask(agentId, taskId);
}

export async function retryAgentTaskAction(agentId: string, taskId: string) {
  return await retryAgentTask(agentId, taskId);
}

export async function getTaskAction(taskId: string) {
  return await getTask(taskId);
}

export async function getAgentTaskStatusAction(
  agentId: string,
  taskId: string
) {
  return await getAgentTaskStatus(agentId, taskId);
}

export async function listTaskArtifactsAction(agentId: string, taskId: string) {
  return await listTaskArtifacts(agentId, taskId);
}

export async function listTaskSandboxFilesAction(
  agentId: string,
  taskId: string,
  prefix = ""
) {
  return await listTaskSandboxFiles(agentId, taskId, prefix);
}

export async function createSkillAction(skill: {
  content?: string | null;
  github_url?: string | null;
  name?: string | null;
  description?: string | null;
}) {
  return await createSkill(skill);
}

export async function uploadSkillAction(formData: FormData) {
  const uploadUrl = `${env.AGENTAREA_API_URL}/v1/workspaces/{workspace}/skills/upload`;

  const response = await workspaceFetch(uploadUrl, {
    method: "POST",
    body: formData,
  });

  if (!response.ok) {
    const errorData = await response.json().catch(() => ({
      detail: "Upload failed",
    }));
    return { data: null, error: errorData };
  }

  const data = await response.json();
  return { data, error: null };
}

export async function checkMCPServerInstanceConfigurationAction(checkRequest: {
  json_spec: Record<string, unknown>;
}) {
  return await checkMCPServerInstanceConfiguration(checkRequest);
}

type ListSkillsActionOptions = {
  page?: number;
  page_size?: number;
  search?: string;
  source_type?: string;
  network_scope?: string;
  from_registry?: boolean;
};

export async function listSkillsAction(
  params: ListSkillsActionOptions & {
    paginated: true;
    include_catalog?: boolean;
  }
): Promise<{
  data: PaginatedResponseSkillResponse | undefined;
  error: unknown;
}>;
export async function listSkillsAction(
  params?: ListSkillsActionOptions & { paginated?: false }
): Promise<{ data: SkillResponse[]; error: unknown }>;
export async function listSkillsAction(
  params: ListSkillsActionOptions & {
    paginated?: boolean;
    include_catalog?: boolean;
  } = {}
): Promise<
  | { data: PaginatedResponseSkillResponse | undefined; error: unknown }
  | { data: SkillResponse[]; error: unknown }
> {
  if (params.paginated) {
    return await listSkills({ ...params, paginated: true });
  }
  return await listSkills({ ...params, paginated: false });
}

export async function createMCPServerInstanceAction(
  instance: McpServerInstanceCreate
) {
  return await createMCPServerInstance(instance);
}

export async function getMCPServerInstanceAction(instanceId: string) {
  return await getMCPServerInstance(instanceId);
}

export async function updateMCPServerInstanceAction(
  instanceId: string,
  instance: McpServerInstanceUpdate
) {
  return await updateMCPServerInstance(instanceId, instance);
}

/** Share a connection with the workspace, or make it its owner's again. */
export async function setConnectionSharingAction(
  connectionId: string,
  shared: boolean
) {
  const result = await setConnectionSharing(connectionId, shared);
  if (!result.error) {
    revalidatePath(await requestWorkspacePath("/connections"));
    revalidatePath(await requestWorkspacePath(`/connections/${connectionId}`));
  }
  return result;
}

/** Lend a personal connection to one member, or take it back from them. */
export async function lendConnectionAction(
  connectionId: string,
  userId: string,
  lent: boolean
) {
  const result = await lendConnection(connectionId, userId, lent);
  if (!result.error) await revalidateConnection(connectionId);
  return result;
}

async function revalidateConnection(connectionId: string) {
  revalidatePath(
    await requestWorkspacePath(`/connections/${connectionId}`),
    "layout"
  );
}

export async function setConnectionAccountsAction(
  connectionId: string,
  accounts: "workspace" | "end_user"
) {
  const result = await setConnectionAccounts(connectionId, accounts);
  if (!result.error) await revalidateConnection(connectionId);
  return result;
}

export async function confirmConnectionAccountAction(
  connectionId: string,
  accountId: string,
  endUserId: string
) {
  const result = await confirmConnectionAccount(
    connectionId,
    accountId,
    endUserId
  );
  if (!result.error) await revalidateConnection(connectionId);
  return result;
}

export async function deleteConnectionAccountAction(
  connectionId: string,
  accountId: string
) {
  const result = await deleteConnectionAccount(connectionId, accountId);
  if (!result.error) await revalidateConnection(connectionId);
  return result;
}

/** A link sent by hand has to outlive a night in someone's chat. */
const HAND_SENT_LINK_SECONDS = 7 * 24 * 60 * 60;

export async function createConnectLinkAction(
  connectionId: string,
  endUserId: string
) {
  return await createConnectSession(connectionId, {
    end_user_id: endUserId,
    expires_in: HAND_SENT_LINK_SECONDS,
  });
}

export async function listProviderSpecsAction(params?: {
  is_builtin?: boolean;
}) {
  return await listProviderSpecs(params);
}

export async function listModelSpecsByProviderAction(providerSpecId: string) {
  return await listModelSpecsByProvider(providerSpecId);
}

export async function listProviderSpecsWithModelsAction(params?: {
  is_builtin?: boolean;
}) {
  return await listProviderSpecsWithModels(params);
}

export async function createProviderConfigAction(config: ProviderConfigCreate) {
  const parsed = zProviderConfigCreate.safeParse(config);
  if (!parsed.success) {
    return {
      data: undefined,
      error: {
        detail: parsed.error.issues.map((issue) => ({
          msg: `${issue.path.join(".")}: ${issue.message}`,
        })),
      },
      status: undefined,
    };
  }
  return await createProviderConfig(parsed.data as ProviderConfigCreate);
}

export async function updateProviderConfigAction(
  configId: string,
  config: ProviderConfigUpdate
) {
  const parsed = zProviderConfigUpdate.safeParse(config);
  if (!parsed.success) {
    return {
      data: undefined,
      error: {
        detail: parsed.error.issues.map((issue) => ({
          msg: `${issue.path.join(".")}: ${issue.message}`,
        })),
      },
      status: undefined,
    };
  }
  return await updateProviderConfig(
    configId,
    parsed.data as ProviderConfigUpdate
  );
}

export async function bulkCreateModelInstancesAction(
  body: ModelInstanceBulkCreateRequest
) {
  return await bulkCreateModelInstances(body);
}

export async function deleteModelInstanceAction(instanceId: string) {
  return await deleteModelInstance(instanceId);
}

export async function upsertModelSpecAction(spec: ModelSpecCreate) {
  const parsed = zModelSpecCreate.safeParse(spec);
  if (!parsed.success) {
    return {
      data: undefined,
      error: {
        detail: parsed.error.issues.map((issue) => ({
          msg: `${issue.path.join(".")}: ${issue.message}`,
        })),
      },
    };
  }
  return await upsertModelSpec(parsed.data as ModelSpecCreate);
}

export async function discoverModelsAction(configId: string) {
  return await discoverModels(configId);
}

export async function startChatGptSignInAction(configId: string) {
  return await startChatGptSignIn(configId);
}

export async function completeChatGptSignInAction(configId: string) {
  return await completeChatGptSignIn(configId);
}

export async function getPlanUsageAction(configId: string) {
  return await getPlanUsage(configId);
}

export async function discoverModelsPreviewAction(body: {
  provider_key: string;
  api_key?: string | null;
  endpoint_url?: string | null;
}) {
  return await discoverModelsPreview(body);
}

export async function listAgentsAction() {
  return await listAgents();
}

export async function listMCPAuthConfigsAction() {
  return await listMCPAuthConfigs();
}

export async function createMCPAuthConfigAction(body: {
  name: string;
  description?: string;
  auth_type: string;
  config?: Record<string, unknown>;
  credentials?: Record<string, unknown>;
}) {
  return await createMCPAuthConfig(body);
}

export async function getSkillAction(skillId: string) {
  return await getSkill(skillId);
}

export async function getSkillContentAction(skillId: string) {
  return await getSkillContent(skillId);
}

export async function loadSkillDetailAction(skillId: string) {
  const [skill, content, files, members, allSkills] = await Promise.all([
    getSkill(skillId),
    getSkillContent(skillId),
    getSkillFiles(skillId),
    listSkillMembers(skillId),
    listSkills(),
  ]);
  return { skill, content, files, members, allSkills };
}

export async function getSkillFileAction(skillId: string, filePath: string) {
  return await getSkillFile(skillId, filePath);
}

export async function updateSkillAction(
  skillId: string,
  skill: {
    name?: string | null;
    description?: string | null;
    content?: string | null;
  }
) {
  return await updateSkill(skillId, skill);
}

export async function installSkillAction(skillId: string) {
  return await installSkill(skillId);
}

export async function updateInstalledSkillAction(
  skillId: string,
  options: { discardChanges?: boolean } = {}
) {
  return await updateInstalledSkill(skillId, options);
}

export async function updateAllSkillsAction() {
  return await updateAllSkills();
}

export async function deleteSkillAction(skillId: string) {
  return await deleteSkill(skillId);
}

/**
 * Take blocked tasks off the inbox, each in its own workspace when it names
 * one. One action for many: the browser runs server actions one at a time.
 * Returns the ids that failed, each with why.
 */
export async function dismissTasksAction(
  tasks: { agentId: string; taskId: string; workspace?: string }[]
): Promise<{ taskId: string; error: string }[]> {
  const outcomes = await Promise.allSettled(
    tasks.map((task) => dismissTask(task.agentId, task.taskId, task.workspace))
  );
  const failed: { taskId: string; error: string }[] = [];
  outcomes.forEach((outcome, index) => {
    const { taskId } = tasks[index];
    if (outcome.status === "rejected") {
      console.error("Failed to dismiss task", taskId, outcome.reason);
      failed.push({ taskId, error: formatApiError(outcome.reason) });
    } else if (outcome.value.error) {
      console.error("Failed to dismiss task", taskId, outcome.value.error);
      failed.push({ taskId, error: formatApiError(outcome.value.error) });
    }
  });
  return failed;
}

/** `workspace` names the task's workspace for a page that lists several. */
export async function resolveEscalationAction(
  agentId: string,
  taskId: string,
  escalationId: string,
  approved: boolean,
  comment: string = "",
  workspace?: string
) {
  return await resolveEscalation(
    agentId,
    taskId,
    escalationId,
    approved,
    comment,
    workspace
  );
}

export async function listPendingEscalationsAction(
  agentId: string,
  taskId: string
) {
  return await listPendingEscalations(agentId, taskId);
}

export async function submitTaskInputAction(
  agentId: string,
  taskId: string,
  submission: {
    input_request_id: string;
    answers: Record<string, unknown>;
    secrets: Record<string, string | { value: string; secret_name?: string }>;
  }
) {
  return await submitTaskInput(agentId, taskId, submission);
}

export async function listSkillMembersAction(skillId: string) {
  return await listSkillMembers(skillId);
}

export async function addSkillMemberAction(
  skillId: string,
  childSkillId: string
) {
  return await addSkillMember(skillId, childSkillId);
}

export async function removeSkillMemberAction(
  skillId: string,
  childSkillId: string
) {
  return await removeSkillMember(skillId, childSkillId);
}

/** Lists a connection's tools again, whatever its kind. */
export async function discoverConnectionToolsAction(connectionId: string) {
  return await discoverConnectionTools(connectionId);
}

export async function getNetworkTopologyAction() {
  return await getNetworkTopology();
}

export async function listTriggersAction(params?: {
  agent_id?: string;
  trigger_type?: TriggerType;
  active_only?: boolean;
}) {
  return await listTriggers(params);
}

export async function listMCPServersAction(params?: {
  status?: string;
  is_public?: boolean;
  tag?: string;
  page?: number;
  page_size?: number;
  search?: string;
}) {
  return await listMCPServers(params);
}

export async function listMCPServerSpecsAction(
  specIds: (string | null | undefined)[]
) {
  return await listMCPServerSpecs(specIds);
}

export async function listOpenAPIConnectionsAction() {
  return await listOpenAPIConnections();
}

/** Connect a catalog API with the keys its form asks for; each call is another connection. */
export async function connectCatalogApiAction(
  itemId: string,
  body: CatalogConnectRequest
): Promise<{ data: ConnectionResponse | null; error: string | null }> {
  if (!isUUID(itemId)) return { data: null, error: "Invalid ID" };
  const parsed = zCatalogConnectRequest.safeParse(body);
  if (!parsed.success) {
    return {
      data: null,
      error: parsed.error.issues[0]?.message ?? "Invalid keys",
    };
  }
  const result = await connectCatalogApi(itemId, parsed.data);
  if (!result.data) {
    return {
      data: null,
      error: apiErrorMessage(result, "Could not connect"),
    };
  }
  revalidatePath(await requestWorkspacePath("/connections"));
  return { data: result.data, error: null };
}

/** Every connection the caller sees, of both kinds (ADR-0071). */
export async function listConnectionsAction() {
  return await listConnections();
}

export async function listMCPServerInstancesAction() {
  return await listMCPServerInstances();
}

export async function probeInstanceAuthAction(instanceId: string) {
  // Validate UUID to prevent SSRF/path injection in downstream fetch URL
  if (!/^[a-f0-9-]{36}$/i.test(instanceId)) {
    return { data: null, error: "Invalid instance ID" };
  }

  const base = new URL(env.AGENTAREA_API_URL);
  base.pathname = `/v1/workspaces/{workspace}/connections/${encodeURIComponent(instanceId)}/probe`;

  const res = await workspaceFetch(base.href, { method: "POST" });
  if (!res.ok) {
    const text = await res.text();
    return { data: null, error: text };
  }
  return { data: await res.json(), error: null };
}

/**
 * Workspace secrets a user may reuse as OAuth app credentials.
 *
 * Shared by every Connect flow that offers "pick from workspace secrets", so
 * they all filter the same way (`owner` set means the secret belongs to another
 * entity and is not reusable).
 */
export async function listWorkspaceSecretsAction(): Promise<
  { data: SecretResponse[]; error: null } | { data: null; error: string }
> {
  const { data, error } = await listSecrets();
  if (error || !data) {
    return {
      data: null,
      error: apiErrorMessage({ error }, "Failed to load workspace secrets"),
    };
  }
  return { data: zListSecretsV1SecretsGetResponse.parse(data), error: null };
}

/**
 * Ask how a connection can be authorized: an existing MCP instance, a catalog
 * MCP spec before any instance exists, a catalog API before it is connected, or
 * an API connection made from the catalog, to sign in again.
 */
export async function oauthPreflightAction(
  target:
    | { instance_id: string }
    | { server_id: string }
    | { catalog_item_id: string }
    | { openapi_connection_id: string }
): Promise<{ data: OAuthPreflightResponse | null; error: string | null }> {
  const [key, id] = Object.entries(target)[0] as [string, string];
  // Validate UUID to prevent SSRF/path injection in downstream fetch URL
  if (!isUUID(id)) {
    return { data: null, error: "Invalid ID" };
  }

  const base = new URL(env.AGENTAREA_API_URL);
  base.pathname = "/v1/workspaces/{workspace}/oauth/preflight";
  base.search = new URLSearchParams({ [key]: id }).toString();

  const res = await workspaceFetch(base.href, { method: "GET" });
  if (!res.ok) {
    return { data: null, error: await readApiError(res) };
  }
  const parsed = zOAuthPreflightResponse.safeParse(await res.json());
  if (!parsed.success) {
    return { data: null, error: "Unexpected OAuth preflight response" };
  }
  return { data: parsed.data, error: null };
}

/** Start a sign-in for an MCP instance or a catalog API; one flow for both. */
export async function oauthAuthorizeAction(body: OAuthAuthorizeRequest) {
  const id =
    body.instance_id ?? body.catalog_item_id ?? body.openapi_connection_id;
  // Validate UUID to prevent SSRF/path injection in downstream fetch URL
  if (!id || !isUUID(id)) {
    return { data: null, error: "Invalid ID", code: null };
  }

  const base = new URL(env.AGENTAREA_API_URL);
  base.pathname = "/v1/workspaces/{workspace}/oauth/authorize";

  const res = await workspaceFetch(base.href, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (!res.ok) {
    // The problem's `code` (e.g. `oauth_app_required`) lets the page offer
    // what does work instead of only showing the failure.
    const problem = await res
      .clone()
      .json()
      .catch(() => null);
    return {
      data: null,
      error: await readApiError(res),
      code: typeof problem?.code === "string" ? problem.code : null,
    };
  }
  const parsed = zOAuthAuthorizeResponse.safeParse(await res.json());
  if (!parsed.success) {
    return {
      data: null,
      error: "Unexpected OAuth authorize response",
      code: null,
    };
  }
  // Authorizing a catalog item made a new connection: the list must show it.
  if (body.catalog_item_id) {
    revalidatePath(await requestWorkspacePath("/connections"));
  }
  return { data: parsed.data, error: null, code: null };
}

type InstallationTarget =
  | { instance_id: string }
  | { openapi_connection_id: string };

function installationURL(path: string, target: InstallationTarget): string {
  const [key, id] = Object.entries(target)[0] as [string, string];
  const base = new URL(env.AGENTAREA_API_URL);
  base.pathname = `/v1/workspaces/{workspace}/oauth/${path}`;
  base.search = new URLSearchParams({ [key]: id }).toString();
  return base.href;
}

/**
 * The installations of the GitHub App a connection signed in through that
 * its GitHub user can access.
 */
export async function listOAuthInstallationsAction(
  target: InstallationTarget
): Promise<{ data: OAuthInstallation[] | null; error: string | null }> {
  // Validate UUID to prevent SSRF/path injection in downstream fetch URL
  if (!isUUID(Object.values(target)[0])) {
    return { data: null, error: "Invalid ID" };
  }
  const res = await workspaceFetch(installationURL("installations", target), {
    method: "GET",
  });
  if (!res.ok) return { data: null, error: await readApiError(res) };
  const parsed = zOAuthInstallationsResponse.safeParse(await res.json());
  if (!parsed.success) {
    return { data: null, error: "Unexpected installations response" };
  }
  return { data: parsed.data.installations, error: null };
}

/** The repositories of one of those installations the user can access. */
export async function listOAuthInstallationRepositoriesAction(
  target: InstallationTarget,
  installationId: number
): Promise<{
  data: OAuthInstallationRepository[] | null;
  error: string | null;
}> {
  if (
    !isUUID(Object.values(target)[0]) ||
    !Number.isSafeInteger(installationId) ||
    installationId < 1
  ) {
    return { data: null, error: "Invalid ID" };
  }
  const url = installationURL(
    `installations/${installationId}/repositories`,
    target
  );
  const res = await workspaceFetch(url, { method: "GET" });
  if (!res.ok) return { data: null, error: await readApiError(res) };
  const parsed = zOAuthInstallationRepositoriesResponse.safeParse(
    await res.json()
  );
  if (!parsed.success) {
    return { data: null, error: "Unexpected repositories response" };
  }
  return { data: parsed.data.repositories, error: null };
}

/**
 * Bind a connection to one installation (and some of its repositories), or
 * back to the user's token with a null installation.
 */
export async function bindOAuthInstallationAction(
  body: OAuthInstallationBindingRequest
): Promise<
  | { data: OAuthInstallationBinding | null; error: null }
  | { data: null; error: string }
> {
  const id = body.instance_id ?? body.openapi_connection_id;
  if (!id || !isUUID(id)) return { data: null, error: "Invalid ID" };
  const base = new URL(env.AGENTAREA_API_URL);
  base.pathname = "/v1/workspaces/{workspace}/oauth/installation";
  const res = await workspaceFetch(base.href, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (!res.ok) return { data: null, error: await readApiError(res) };
  const parsed = zOAuthInstallationBindingResponse.safeParse(await res.json());
  if (!parsed.success) {
    return { data: null, error: "Unexpected installation binding response" };
  }
  return { data: parsed.data.installation_binding, error: null };
}

/**
 * Finish a sign-in the provider sent back: the API exchanges the code only
 * for the person who started it. Returns where to land, a failure included.
 */
export async function oauthFinishAction(token: string): Promise<string> {
  const base = new URL(env.AGENTAREA_API_URL);
  base.pathname = "/v1/oauth/finish";

  const res = await workspaceFetch(base.href, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ token }),
  });
  const parsed = res.ok
    ? zOAuthFinishResponse.safeParse(await res.json())
    : null;
  if (parsed?.success) {
    return parsed.data.location;
  }
  const reason = parsed
    ? "Unexpected OAuth finish response"
    : await readApiError(res);
  return `/?${new URLSearchParams({ oauth: "error", reason })}`;
}

/**
 * Decode a FastAPI error body into a sentence.
 *
 * `res.text()` on its own puts the raw `{"detail":{...}}` envelope in front of
 * the user, which is how "this connection needs an OAuth app" used to reach
 * them as JSON.
 */
async function readApiError(res: Response) {
  const text = await res.text();
  try {
    return apiErrorMessage(
      { error: JSON.parse(text), status: res.status },
      "Request failed"
    );
  } catch {
    return text || `Request failed (${res.status})`;
  }
}

export async function validateConnectionAction(
  url: string,
  headers: Record<string, string>,
  serverId?: string
) {
  const res = await workspaceFetch(
    `${env.AGENTAREA_API_URL}/v1/workspaces/{workspace}/connections/mcp/validate-connection`,
    {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ url, headers, server_id: serverId }),
    }
  );
  if (!res.ok) {
    const text = await res.text();
    return { data: null, error: text };
  }
  return { data: await res.json(), error: null };
}

// Client (agent-proxy) Actions
export async function listClientsAction() {
  return await listClients();
}

export async function createClientAction(payload: {
  name: string;
  description?: string | null;
  kind?: string;
}) {
  return await createClient(payload);
}

export async function deleteClientAction(clientId: string) {
  return await deleteClient(clientId);
}

export async function addSkillToClientAction(
  clientId: string,
  skillId: string
) {
  return await addSkillToClient(clientId, skillId);
}

export async function removeSkillFromClientAction(
  clientId: string,
  skillId: string
) {
  return await removeSkillFromClient(clientId, skillId);
}

export async function addConnectionToClientAction(
  clientId: string,
  connectionId: string,
  namespacePrefix?: string | null,
  allowedTools?: string[] | null
) {
  return await addConnectionToClient(
    clientId,
    connectionId,
    namespacePrefix,
    allowedTools
  );
}

export async function removeConnectionFromClientAction(
  clientId: string,
  connectionId: string
) {
  return await removeConnectionFromClient(clientId, connectionId);
}

export async function addPlatformToolsetToClientAction(
  clientId: string,
  toolset: string,
  disabledMethods: string[] | null
) {
  return await addPlatformToolsetToClient(clientId, toolset, disabledMethods);
}

export async function removePlatformToolsetFromClientAction(
  clientId: string,
  toolset: string
) {
  return await removePlatformToolsetFromClient(clientId, toolset);
}

// Project Actions
export async function listProjectsAction() {
  return await listProjects();
}

export async function listPoliciesAction() {
  return await listPolicies({ enabled: true });
}

export async function getViewerCapabilitiesAction() {
  return await getViewerCapabilities();
}

export async function getProjectAction(projectId: string) {
  return await getProject(projectId);
}

/** A schema failure in the API's own `{ detail: [{ msg }] }` error shape. */
function invalidInput(error: ZodError) {
  return {
    data: undefined,
    error: {
      detail: error.issues.map((issue) => ({
        msg: `${issue.path.join(".")}: ${issue.message}`,
      })),
    },
    status: undefined,
  };
}

export async function createProjectAction(project: ProjectCreate) {
  const parsed = zProjectCreate.safeParse(project);
  if (!parsed.success) return invalidInput(parsed.error);
  return await createProject(parsed.data);
}

export async function updateProjectAction(
  projectId: string,
  project: ProjectUpdate
) {
  const parsed = zProjectUpdate.safeParse(project);
  if (!parsed.success) return invalidInput(parsed.error);
  return await updateProject(projectId, parsed.data);
}

export async function deleteProjectAction(projectId: string) {
  return await deleteProject(projectId);
}

export async function addSkillToProjectAction(
  projectId: string,
  skillId: string
) {
  return await addSkillToProject(projectId, skillId);
}

export async function removeSkillFromProjectAction(
  projectId: string,
  skillId: string
) {
  return await removeSkillFromProject(projectId, skillId);
}

export async function addAgentToProjectAction(
  projectId: string,
  agentId: string
) {
  return await addAgentToProject(projectId, agentId);
}

export async function removeAgentFromProjectAction(
  projectId: string,
  agentId: string
) {
  return await removeAgentFromProject(projectId, agentId);
}

export async function addConnectionToProjectAction(
  projectId: string,
  connectionId: string
) {
  return await addConnectionToProject(projectId, connectionId);
}

export async function removeConnectionFromProjectAction(
  projectId: string,
  connectionId: string
) {
  return await removeConnectionFromProject(projectId, connectionId);
}

export async function listProjectFilesAction(projectId: string) {
  return await listProjectFiles(projectId);
}

export async function createProjectDirectoryAction(
  projectId: string,
  body: CreateProjectDirectoryRequest
) {
  if (!/^[a-f0-9-]{36}$/.test(projectId)) {
    return { data: null, error: { detail: "Invalid project ID" } };
  }
  const parsed = zCreateProjectDirectoryRequest.safeParse(body);
  if (!parsed.success) return { data: null, error: parsed.error.flatten() };
  return await createProjectDirectory(projectId, parsed.data);
}

export async function planProjectUploadsAction(
  projectId: string,
  files: UploadPlanEntry[]
) {
  // Validate projectId as UUID to prevent path traversal / SSRF
  if (!/^[a-f0-9-]{36}$/.test(projectId)) {
    return { data: null, error: { detail: "Invalid project ID" } };
  }
  const parsed = zUploadPlanRequest.safeParse({ files });
  if (!parsed.success) return { data: null, error: parsed.error.flatten() };
  return await planProjectUploads(projectId, parsed.data);
}

export async function downloadProjectFileAction(
  projectId: string,
  filePath: string
) {
  return await downloadProjectFile(projectId, filePath);
}

export async function listWorkspaceFilesAction() {
  return await listWorkspaceFiles();
}

export async function createWorkspaceDirectoryAction(
  body: CreateWorkspaceDirectoryRequest
) {
  const parsed = zCreateWorkspaceDirectoryRequest.safeParse(body);
  if (!parsed.success) return { data: null, error: parsed.error.flatten() };
  return await createWorkspaceDirectory(parsed.data);
}

export async function planWorkspaceUploadsAction(files: UploadPlanEntry[]) {
  const parsed = zUploadPlanRequest.safeParse({ files });
  if (!parsed.success) return { data: null, error: parsed.error.flatten() };
  return await planWorkspaceUploads(parsed.data);
}

export async function deleteWorkspaceFileAction(filePath: string) {
  const encoded = filePath
    .split("/")
    .filter(Boolean)
    .map(encodeURIComponent)
    .join("/");

  const response = await workspaceFetch(
    `${env.AGENTAREA_API_URL}/v1/workspaces/{workspace}/files/${encoded}`,
    {
      method: "DELETE",
    }
  );

  if (!response.ok) {
    const errorData = await response.json().catch(() => ({
      detail: "Delete failed",
    }));
    return { data: null, error: errorData };
  }

  return { data: await response.json(), error: null };
}

export async function moveWorkspaceFileAction(
  source: string,
  destination: string
) {
  const response = await workspaceFetch(
    `${env.AGENTAREA_API_URL}/v1/workspaces/{workspace}/files/move`,
    {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ source, destination }),
    }
  );

  if (!response.ok) {
    const errorData = await response.json().catch(() => ({
      detail: "Move failed",
    }));
    return { data: null, error: errorData };
  }

  return { data: await response.json(), error: null };
}

export async function downloadWorkspaceFileAction(filePath: string) {
  return await downloadWorkspaceFile(filePath);
}

export async function workspaceFileHistoryAction(filePath: string) {
  const result = await workspaceFileHistory(filePath);
  if (result.error || !result.data) return result;

  const events = result.data.events;
  const actorIds = [
    ...new Set(
      events
        .map((event) =>
          event.actor_type === "agent" ? event.agent_id : event.created_by
        )
        .filter((id): id is string => Boolean(id))
    ),
  ];
  const names = new Map<string, string>();
  if (actorIds.length > 0) {
    try {
      const principals = await resolvePrincipals(actorIds);
      for (const principal of principals.data ?? []) {
        const name = principal.display_name?.trim() || principal.email?.trim();
        if (name) names.set(principal.id, name);
      }
    } catch (error) {
      console.error("Failed to resolve file history actors", error);
    }
  }

  return {
    ...result,
    data: {
      ...result.data,
      events: events.map((event) => ({
        ...event,
        actor_display_name:
          names.get(
            event.actor_type === "agent"
              ? (event.agent_id ?? "")
              : event.created_by
          ) ?? null,
      })),
    },
  };
}

export async function restoreWorkspaceFileAction(previousPath: string) {
  return await restoreWorkspaceFile(previousPath);
}

export async function previewOpenAPISpecAction(body: {
  spec_url?: string;
  spec_json?: string;
}) {
  return await previewOpenAPISpec(body);
}

// Wallet actions
export async function getAgentWalletAction(agentId: string) {
  return await getAgentWallet(agentId);
}

export async function createAgentWalletAction(
  agentId: string,
  body: CreateWalletRequest
) {
  return await createAgentWallet(agentId, body);
}

export async function updateAgentWalletAction(
  agentId: string,
  body: UpdateWalletRequest
) {
  return await updateAgentWallet(agentId, body);
}

export async function deleteAgentWalletAction(agentId: string) {
  return await deleteAgentWallet(agentId);
}

export async function getAgentWalletPaymentsAction(
  agentId: string,
  params?: {
    protocol?: string;
    status?: string;
    page?: number;
    page_size?: number;
  }
) {
  return await getAgentWalletPayments(agentId, params);
}

export async function updateWorkspaceSettingsAction(
  monthly_cap_usd: number | null
) {
  try {
    return await updateWorkspaceSettings(monthly_cap_usd);
  } catch (err) {
    console.error("Failed to update workspace settings", err);
    return { data: undefined, error: formatApiError(err), status: undefined };
  }
}

// getPricingCurrency() never guesses a currency on failure — pass that
// failure through as an explicit error rather than papering over it here.
// Callers (useCurrency()) must treat a null/error result as "unknown", never
// as USD.
export async function getPricingCurrencyAction() {
  const result = await getPricingCurrency();
  if (!result.ok) {
    return { data: null, error: "Currency unavailable" };
  }
  return { data: { currency: result.currency }, error: null };
}

/** Display names of the principals `ids` names; an id nothing resolves is absent. */
export async function principalNamesAction(
  ids: string[]
): Promise<Record<string, string>> {
  const names: Record<string, string> = {};
  const principals = await resolvePrincipals([...new Set(ids)]);
  for (const principal of principals.data ?? []) {
    const name = principal.display_name?.trim() || principal.email?.trim();
    if (name) names[principal.id] = name;
  }
  return names;
}

/** One section of a folder's work: its rows, or why they did not load. */
export type FolderSection<T> = { items: T[] } | { error: string };

export type FolderWork = {
  tasks: FolderSection<TaskResponse>;
  triggers: FolderSection<TriggerResponse>;
  waiting: FolderSection<TaskResponse>;
};

/**
 * What the agents of a folder are doing: their latest tasks, their schedules
 * and events, and what waits on a person. Each section fails on its own.
 */
export async function folderWorkAction(
  agentIds: string[]
): Promise<FolderWork> {
  const section = async <T>(
    load: (agentId: string) => Promise<T[]>,
    label: string
  ): Promise<FolderSection<T>> => {
    try {
      return { items: (await Promise.all(agentIds.map(load))).flat() };
    } catch (err) {
      console.error(`Failed to load the folder's ${label}`, err);
      return { error: formatApiError(err) };
    }
  };
  const must = <T>(res: { data?: T; error?: unknown }): T => {
    if (res.error !== undefined && res.error !== null) throw res.error;
    if (res.data === undefined) throw new Error("empty response");
    return res.data;
  };
  const [tasks, triggers, waiting] = await Promise.all([
    section(async (id) => {
      const data = must(await listAgentTasks(id, { limit: 10 }));
      return Array.isArray(data) ? data : [];
    }, "tasks"),
    section(async (id) => {
      const data = must(await listTriggers({ agent_id: id }));
      return Array.isArray(data) ? data : [];
    }, "triggers"),
    section(
      async (id) => must(await getInbox({ agent_id: id })).items ?? [],
      "inbox"
    ),
  ]);
  return { tasks, triggers, waiting };
}
