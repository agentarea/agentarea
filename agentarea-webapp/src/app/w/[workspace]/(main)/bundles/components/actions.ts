"use server";

import { getTranslations } from "next-intl/server";
import { revalidatePath } from "next/cache";
import { z } from "zod";
import type {
  AgentResponse,
  AnalyzeRequest,
  CatalogKeyFieldResponse,
  ImportPreview,
  InstallRequest,
  InstallResult,
  ModelInstanceResponse,
  OAuthPreflightResponse,
  RegistryItemResponse,
  SkillFileResponse,
} from "@/api/client/types.gen";
import {
  zAgentUpdate,
  zAnalyzeBundleV1BundlesAnalyzePostBody,
  zAnalyzeBundleV1BundlesAnalyzePostResponse,
  zBrowseCatalogV1RegistriesCatalogBrowseGetResponse,
  zGetAgentV1AgentsAgentIdGetResponse,
  zGetCatalogItemV1RegistriesCatalogItemsItemIdGetResponse,
  zGetSkillContentV1SkillsSkillIdContentGetResponse,
  zInstallAgentV1AgentsAgentIdInstallPostResponse,
  zInstallBundleV1BundlesInstallPostBody,
  zInstallBundleV1BundlesInstallPostResponse,
  zInstallSkillV1SkillsSkillIdInstallPostResponse,
  zListAgentsV1AgentsGetResponse,
  zListModelInstancesV1ModelInstancesGetResponse,
  zListSkillFilesV1SkillsSkillIdFilesGetResponse,
  zUpdateAgentV1AgentsAgentIdPatchResponse,
} from "@/api/client/zod.gen";
import {
  analyzeBundle,
  browseCatalog,
  getAgent,
  getCatalogConnectForm,
  getCatalogItem,
  getMCPServer,
  getSkillContent,
  getSkillFile,
  getSkillFiles,
  installAgent,
  installBundle,
  installSkill,
  listAgents,
  listModelInstances,
  listTaskDefinitions,
  runTaskDefinition,
  updateAgent,
} from "@/lib/api";
import {
  oauthPreflightAction,
  validateConnectionAction,
} from "@/lib/server-actions";
import { requestWorkspacePath } from "@/lib/workspace-request";
import {
  authModeFromValidation,
  modeFromMethods,
  withDeclaredFields,
  type AuthMode,
  type ValidationOutcome,
} from "../../connections/create/[id]/auth-mode";
import {
  credentialFieldsFromSpec,
  remoteHeaderFields,
  type CredentialFieldSpec,
} from "../../connections/credential-fields";
import {
  PAGE,
  REGISTRY_TYPE,
  TYPE_KEYS,
  type CatalogHosting,
  type CatalogPricing,
  type CatalogProtocol,
  type CatalogType,
} from "./catalog-data";

export type AgentLite = { id: string; name: string };
export type WorkspaceModel = ModelInstanceResponse;

// The reusable-secret list lives in @/lib/server-actions, where every Connect
// flow imports it from directly. Re-exporting it through here is illegal in a
// "use server" module — only async function declarations may be exported — and
// it also dragged this whole module into the bundle of anything that wanted
// one function out of it.

export type ActionResult<T> = { data?: T; error?: unknown; status?: number };

/** A response that does not match the contract is a failure, with the path. */
function checked<S extends z.ZodTypeAny>(
  schema: S,
  value: unknown,
  status?: number
): ActionResult<z.infer<S>> {
  const parsed = schema.safeParse(value);
  if (parsed.success) return { data: parsed.data, status };
  return {
    error: {
      detail: parsed.error.issues.map((issue) => ({
        msg: `${issue.path.join(".") || "response"}: ${issue.message}`,
      })),
    },
    status,
  };
}

function assertCatalogType(type: CatalogType): CatalogType {
  if (!TYPE_KEYS.includes(type)) {
    throw new Error("Invalid catalog type");
  }
  return type;
}

export type CatalogPageResult = {
  items: RegistryItemResponse[];
  /** Items matching the filters across the whole catalog, not just this page. */
  total: number;
  categories: { value: string; count: number }[];
  protocols: { value: string; count: number }[];
  hostings: { value: string; count: number }[];
  pricings: { value: string; count: number }[];
};

/**
 * One page of a catalog type, filtered/sorted/paged by the server.
 *
 * Only used for infinite-scroll appends -- the first page of every filter
 * combination is server-rendered by the explore page itself.
 */
export async function fetchCatalogPageAction(params: {
  type: CatalogType;
  offset: number;
  q?: string;
  category?: string;
  protocol?: CatalogProtocol;
  hosting?: CatalogHosting;
  pricing?: CatalogPricing;
  sort?: string;
}): Promise<ActionResult<CatalogPageResult>> {
  const {
    items,
    total,
    categories,
    protocols,
    hostings,
    pricings,
    error,
    status,
  } = await browseCatalog({
    registryType: REGISTRY_TYPE[assertCatalogType(params.type)],
    q: params.q,
    category: params.category,
    protocol: params.protocol,
    hosting: params.hosting,
    pricing: params.pricing,
    sort: params.sort,
    limit: PAGE,
    offset: params.offset,
  });
  if (error) return { error, status };
  const parsed = checked(
    zBrowseCatalogV1RegistriesCatalogBrowseGetResponse,
    { items, total, categories, protocols, hostings, pricings },
    status
  );
  if (!parsed.data) return { error: parsed.error, status: parsed.status };
  return {
    data: {
      items: parsed.data.items,
      total: parsed.data.total,
      categories: parsed.data.categories,
      protocols: parsed.data.protocols ?? [],
      hostings: parsed.data.hostings ?? [],
      pricings: parsed.data.pricings ?? [],
    },
    status,
  };
}

export async function fetchCatalogItemAction(
  itemId: string
): Promise<ActionResult<RegistryItemResponse>> {
  const { data, error, status } = await getCatalogItem(itemId);
  if (error || !data) return { error, status };
  return checked(
    zGetCatalogItemV1RegistriesCatalogItemsItemIdGetResponse,
    data,
    status
  );
}

/** What connecting a catalog item asks for, once the vendor was asked. */
export type CatalogSetup =
  /** An HTTP API that takes keys. */
  | { kind: "api_key"; fields: CatalogKeyFieldResponse[] }
  /** An HTTP API signed in to. */
  | { kind: "api_oauth"; preflight: OAuthPreflightResponse }
  /**
   * An MCP server the vendor hosts: a sign-in when it offers one, the headers
   * to fill in by hand, or neither when it is open to anyone.
   */
  | {
      kind: "mcp";
      serverId: string;
      endpointUrl: string;
      preflight: OAuthPreflightResponse | null;
      fields: CredentialFieldSpec[];
    };

export async function fetchCatalogMcpSetupAction(
  itemId: string
): Promise<ActionResult<CatalogSetup>> {
  const t = await getTranslations("MCPServersPage.createInstance.connect");
  const { data: server, error, status } = await getMCPServer(itemId);
  if (error || !server) return { error, status };
  const endpointUrl = server.remote_url ?? "";

  const known = server.json_spec?.auth_methods;
  const methods = Array.isArray(known)
    ? known.filter((method): method is string => typeof method === "string")
    : [];
  const declared = remoteHeaderFields(server);
  let mode: AuthMode;
  if (methods.length > 0) {
    mode = modeFromMethods(methods);
  } else {
    const probe = await validateConnectionAction(endpointUrl, {}, server.id);
    const outcome = probe.data as ValidationOutcome | null;
    mode = outcome ? authModeFromValidation(outcome) : "error";
    if (mode === "error" && declared.length === 0) {
      return { error: { detail: outcome?.errors?.[0] ?? t("probeFailed") } };
    }
  }
  mode = withDeclaredFields(mode, declared.length > 0);

  let preflight: OAuthPreflightResponse | null = null;
  if (mode === "oauth" || mode === "both") {
    const signIn = await oauthPreflightAction({ server_id: server.id });
    if (!signIn.data) return { error: { detail: signIn.error } };
    preflight = signIn.data;
  }
  const fields =
    declared.length > 0
      ? declared.map((field) => ({
          ...field,
          isRequired: field.isRequired ?? field.required ?? false,
        }))
      : credentialFieldsFromSpec(server, t("tokenPlaceholder"));
  return {
    data: {
      kind: "mcp",
      serverId: server.id,
      endpointUrl,
      preflight,
      fields: mode === "none" ? [] : fields,
    },
  };
}

export async function fetchCatalogApiSetupAction(
  itemId: string
): Promise<ActionResult<CatalogSetup>> {
  const { data: form, error, status } = await getCatalogConnectForm(itemId);
  if (error || !form) return { error, status };
  if (form.auth === "api_key") {
    return { data: { kind: "api_key", fields: form.fields ?? [] }, status };
  }
  const preflight = await oauthPreflightAction({ catalog_item_id: itemId });
  if (!preflight.data) return { error: { detail: preflight.error } };
  return { data: { kind: "api_oauth", preflight: preflight.data } };
}

export async function analyzeBundleAction(
  input: AnalyzeRequest
): Promise<ActionResult<ImportPreview>> {
  const body = checked(zAnalyzeBundleV1BundlesAnalyzePostBody, input);
  if (!body.data) return { error: body.error, status: body.status };
  const { data, error, status } = await analyzeBundle(body.data);
  if (error || !data) return { error, status };
  return checked(zAnalyzeBundleV1BundlesAnalyzePostResponse, data, status);
}

export async function installBundleAction(
  input: InstallRequest
): Promise<ActionResult<InstallResult>> {
  const body = checked(zInstallBundleV1BundlesInstallPostBody, input);
  if (!body.data) return { error: body.error, status: body.status };
  const { data, error, status } = await installBundle(body.data);
  if (error || !data) return { error, status };
  return checked(zInstallBundleV1BundlesInstallPostResponse, data, status);
}

export async function installCatalogAgentAction(
  agentId: string
): Promise<ActionResult<AgentResponse>> {
  const { data, error, status } = await installAgent(agentId);
  if (error || !data) return { error, status };
  return checked(zInstallAgentV1AgentsAgentIdInstallPostResponse, data, status);
}

export async function listWorkspaceAgentsAction(): Promise<
  ActionResult<AgentLite[]>
> {
  const { data, error, status } = await listAgents();
  if (error || !data) return { error, status };
  const agents = checked(zListAgentsV1AgentsGetResponse, data, status);
  if (!agents.data) return { error: agents.error, status: agents.status };
  return {
    data: agents.data.map((agent) => ({ id: agent.id, name: agent.name })),
    status,
  };
}

export async function listActiveModelInstancesAction() {
  const result = await listModelInstances({ is_active: true, kind: "chat" });
  const data: WorkspaceModel[] | undefined = result.data
    ? zListModelInstancesV1ModelInstancesGetResponse.parse(result.data)
    : undefined;
  return { data, error: result.error, status: result.status };
}

/** Resolves to the tenant skill id the install created. */
export async function installCatalogSkillAction(
  skillId: string
): Promise<ActionResult<string>> {
  const { data, error, status } = await installSkill(skillId);
  if (error || !data) return { error, status };
  const skill = checked(
    zInstallSkillV1SkillsSkillIdInstallPostResponse,
    data,
    status
  );
  if (!skill.data) return { error: skill.error, status: skill.status };
  return { data: skill.data.id, status };
}

export async function addCatalogSkillToAgentAction(
  skillId: string,
  agentId: string
): Promise<ActionResult<string>> {
  const installed = await installCatalogSkillAction(skillId);
  if (!installed.data)
    return { error: installed.error, status: installed.status };
  return addSkillToAgentAction(installed.data, agentId);
}

/** Give a workspace skill to an agent, beside the ones it has. */
export async function addSkillToAgentAction(
  tenantSkillId: string,
  agentId: string
): Promise<ActionResult<string>> {
  const agentRes = await getAgent(agentId);
  if (agentRes.error || !agentRes.data) {
    return { error: agentRes.error, status: agentRes.status };
  }
  const agent = checked(
    zGetAgentV1AgentsAgentIdGetResponse,
    agentRes.data,
    agentRes.status
  );
  if (!agent.data) return { error: agent.error, status: agent.status };

  const currentSkillIds = (agent.data.skills ?? [])
    .map((skill) => (typeof skill.id === "string" ? skill.id : null))
    .filter((id): id is string => Boolean(id));
  const body = checked(zAgentUpdate, {
    skill_ids: Array.from(new Set([...currentSkillIds, tenantSkillId])),
  });
  if (!body.data) return { error: body.error, status: body.status };
  const updated = await updateAgent(agentId, body.data);
  if (updated.error || !updated.data) {
    return { error: updated.error, status: updated.status };
  }
  const parsed = checked(
    zUpdateAgentV1AgentsAgentIdPatchResponse,
    updated.data,
    updated.status
  );
  if (!parsed.data) return { error: parsed.error, status: parsed.status };
  revalidatePath(await requestWorkspacePath(`/skills/${tenantSkillId}`));
  return { data: tenantSkillId, status: updated.status };
}

export async function listSkillFilesAction(skillId: string) {
  const result = await getSkillFiles(skillId);
  const data: SkillFileResponse[] | undefined = result.data
    ? zListSkillFilesV1SkillsSkillIdFilesGetResponse.parse(result.data).files
    : undefined;
  return { data, error: result.error, status: result.status };
}

export async function getSkillMarkdownAction(skillId: string) {
  const result = await getSkillContent(skillId);
  const data = result.data
    ? zGetSkillContentV1SkillsSkillIdContentGetResponse.parse(result.data)
        .content
    : undefined;
  return { data, error: result.error, status: result.status };
}

export async function getSkillFileUrlAction(skillId: string, path: string) {
  const result = await getSkillFile(skillId, path, { redirect: false });
  const data = result.data
    ? z.object({ url: z.string() }).parse(result.data).url
    : undefined;
  return { data, error: result.error, status: result.status };
}

// The API's ceiling for one page of saved tasks.
const ALL_SAVED_TASKS = 1000;

/**
 * The saved task an installed bundle wrote for one of its tasks: the one
 * called `name`, or, when several are, the one that still asks `prompt`. Null
 * when none is, or several still are and so none can be told for the bundle's.
 */
export async function findSavedTaskAction(
  name: string,
  prompt: string
): Promise<ActionResult<string | null>> {
  const { data, error, status } = await listTaskDefinitions({
    limit: ALL_SAVED_TASKS,
  });
  if (error || !data) return { error, status };
  const named = data.filter((d) => d.name === name);
  const pick =
    named.length === 1
      ? named
      : named.filter((d) => d.description.trim() === prompt.trim());
  return { data: pick.length === 1 ? pick[0].id : null, status };
}

/**
 * Analyzes a catalog bundle, read by its item id on the server, as it would
 * install into this workspace; the browser never holds the bundle itself.
 */
export async function analyzeCatalogBundleAction(
  itemId: string
): Promise<ActionResult<ImportPreview>> {
  const item = await fetchCatalogItemAction(itemId);
  if (!item.data) return { error: item.error, status: item.status };
  return analyzeBundleAction({ source: JSON.stringify(item.data.spec) });
}

/** Starts the saved task as saved; the id of the run, or why it was refused. */
export async function runCatalogTaskAction(
  definitionId: string
): Promise<ActionResult<string>> {
  const { data, error, status } = await runTaskDefinition(definitionId);
  if (error || !data) return { error, status };
  return { data: data.id, status };
}
