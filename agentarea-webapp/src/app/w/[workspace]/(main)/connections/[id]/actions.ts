"use server";

import { getTranslations } from "next-intl/server";
import { revalidatePath } from "next/cache";
import type { ConnectionUpdate } from "@/api/client/types.gen";
import { zConnectionUpdate } from "@/api/client/zod.gen";
import {
  deleteConnection,
  getConnection,
  updateConnection,
  verifyMCPServerInstance,
} from "@/lib/api";
import { apiErrorMessage } from "@/lib/api-errors";
import { requestWorkspacePath } from "@/lib/workspace-request";
import { mcpInstanceOf } from "../connection-item";
import { editableInstanceSpec } from "../credential-fields";
import { egressExitUpdateSpec } from "../egress-exit";
import {
  openapiToolPolicyTarget,
  toolPolicyTarget,
  type ToolPolicy,
} from "../tool-policy";
import {
  writeToolPolicies,
  type ToolPolicyWriteResult,
} from "../tool-policy-write";

export async function verifyInstance(instanceId: string) {
  return verifyMCPServerInstance(instanceId);
}

/**
 * A sign-in just finished on this connection (the OAuth callback lands here):
 * the list and the connection's pages drop anything rendered before it.
 */
export async function signInFinishedAction(connectionId: string) {
  revalidatePath(await requestWorkspacePath("/connections"));
  revalidatePath(await requestWorkspacePath(`/connections/${connectionId}`));
}

/** Delete a connection of either kind (ADR-0071). */
export async function deleteConnectionAction(connectionId: string) {
  const result = await deleteConnection(connectionId);
  if (!result.error) {
    revalidatePath(await requestWorkspacePath("/connections"));
  }
  return result;
}

/**
 * Change a connection of either kind: its own fields (name, description,
 * cost) at the top, its kind's under `mcp` or `openapi`.
 */
export async function updateConnectionAction(
  connectionId: string,
  body: ConnectionUpdate
) {
  const parsed = zConnectionUpdate.safeParse(body);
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
  const result = await updateConnection(connectionId, parsed.data);
  if (!result.error) {
    revalidatePath(await requestWorkspacePath(`/connections/${connectionId}`));
  }
  return result;
}

/**
 * Bind the exit a container connection leaves through, or unbind with null.
 * The update replaces the whole spec, so it is built from the stored one.
 */
export async function bindEgressExitAction(
  instanceId: string,
  exitId: string | null
): Promise<{ ok: true } | { ok: false; error: string }> {
  const t = await getTranslations("EgressExits.section");
  const current = await getConnection(instanceId);
  if (current.error || !current.data) {
    return { ok: false, error: apiErrorMessage(current, t("saveFailed")) };
  }
  const instance = mcpInstanceOf(current.data);
  const result = await updateConnection(instanceId, {
    mcp: { json_spec: egressExitUpdateSpec(instance.json_spec ?? {}, exitId) },
  });
  if (result.error) {
    return { ok: false, error: apiErrorMessage(result, t("saveFailed")) };
  }
  revalidatePath(await requestWorkspacePath(`/connections/${instanceId}`));
  return { ok: true };
}

/**
 * Run a copy of the server for each task, or one for all. The update replaces
 * the whole spec, so it is built from the stored one.
 */
export async function setPerTaskAction(
  instanceId: string,
  perTask: boolean
): Promise<{ error?: string }> {
  const t = await getTranslations("ServerCopies");
  const current = await getConnection(instanceId);
  if (current.error || !current.data) {
    return { error: apiErrorMessage(current, t("saveFailed")) };
  }
  const spec = editableInstanceSpec(
    mcpInstanceOf(current.data).json_spec ?? {}
  );
  const result = await updateConnection(instanceId, {
    mcp: { json_spec: { ...spec, per_task: perTask } },
  });
  if (result.error) {
    return { error: apiErrorMessage(result, t("saveFailed")) };
  }
  revalidatePath(await requestWorkspacePath(`/connections/${instanceId}`));
  return {};
}

/** Set the workspace default for tools of this MCP server. */
export async function setToolPoliciesAction(
  instanceId: string,
  toolNames: string[],
  policy: ToolPolicy
): Promise<ToolPolicyWriteResult> {
  return writeToolPolicies({
    connectionId: instanceId,
    toolNames,
    policy,
    targetOf: toolPolicyTarget,
    toolsPath: (id) => `/connections/${id}/tools`,
  });
}

/** Set the workspace default for operations of this API connection. */
export async function setOpenAPIToolPoliciesAction(
  connectionId: string,
  toolNames: string[],
  policy: ToolPolicy
): Promise<ToolPolicyWriteResult> {
  return writeToolPolicies({
    connectionId,
    toolNames,
    policy,
    targetOf: openapiToolPolicyTarget,
    toolsPath: (id) => `/connections/${id}/tools`,
  });
}
