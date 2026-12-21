"use server";

import { revalidatePath } from "next/cache";
import { setClientDataplane, updateClient } from "@/lib/api";
import { apiErrorMessage } from "@/lib/api-errors";
import { requestWorkspacePath } from "@/lib/workspace-request";

async function revalidateClient(clientId: string) {
  revalidatePath(await requestWorkspacePath(`/clients/${clientId}`));
}

export async function saveClientDetailsAction(
  clientId: string,
  form: FormData
): Promise<{ error: string | null }> {
  const description = String(form.get("description") ?? "").trim();
  const result = await updateClient(clientId, {
    name: String(form.get("name") ?? "").trim(),
    description: description || null,
  });
  if (result.error) {
    return { error: apiErrorMessage(result, "The harness could not be saved") };
  }
  await revalidateClient(clientId);
  return { error: null };
}

export async function setRunnerModelAction(
  clientId: string,
  model: string
): Promise<{ error: string | null }> {
  const result = await updateClient(clientId, { default_model: model });
  if (result.error) {
    return { error: apiErrorMessage(result, "The model could not be saved") };
  }
  await revalidateClient(clientId);
  return { error: null };
}

/** The hosts from the form's textarea, one per line or comma-separated. */
export async function saveAllowDomainsAction(
  clientId: string,
  _previous: { error: string | null },
  form: FormData
): Promise<{ error: string | null }> {
  const domains = String(form.get("allow_domains") ?? "")
    .split(/[\s,]+/)
    .map((domain) => domain.trim())
    .filter(Boolean);
  const result = await updateClient(clientId, { allow_domains: domains });
  if (result.error) {
    return { error: apiErrorMessage(result, "The domains could not be saved") };
  }
  await revalidateClient(clientId);
  return { error: null };
}

/** Whether the client's runner runs its CLI's commands sandboxed. */
export async function setRunnerSandboxAction(
  clientId: string,
  sandbox: boolean
): Promise<{ error: string | null }> {
  const result = await updateClient(clientId, { sandbox });
  if (result.error) {
    return {
      error: apiErrorMessage(result, "The sandbox setting could not be saved"),
    };
  }
  await revalidateClient(clientId);
  return { error: null };
}

/** The machine the client's turns run on; null runs them on none. */
export async function setClientMachineAction(
  clientId: string,
  dataplaneId: string | null
): Promise<{ error: string | null }> {
  const result = await setClientDataplane(clientId, dataplaneId);
  if (result.error) {
    return {
      error: apiErrorMessage(result, "The machine could not be saved"),
    };
  }
  await revalidateClient(clientId);
  return { error: null };
}
