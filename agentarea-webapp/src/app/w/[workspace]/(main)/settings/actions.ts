"use server";

import { getTranslations } from "next-intl/server";
import { revalidatePath } from "next/cache";
import {
  archiveWorkspace,
  deleteWorkspaceLogo,
  exportWorkspaceConfig,
  uploadWorkspaceLogo,
} from "@/lib/api";
import { apiErrorMessage } from "@/lib/api-errors";
import { getLandingWorkspacePath } from "@/lib/workspace-context";
import { WORKSPACE_HOME } from "@/lib/workspace-routes";

/** Archives the page's workspace; `path` is where the caller goes from it. */
export async function archiveWorkspaceAction(): Promise<
  { path: string; error?: never } | { path?: never; error: string }
> {
  const result = await archiveWorkspace();
  if (result.error || !result.data) {
    const t = await getTranslations("SettingsPage.workspace");
    return { error: apiErrorMessage(result, t("archiveFailed")) };
  }
  return { path: await getLandingWorkspacePath(WORKSPACE_HOME) };
}

export async function exportWorkspaceAction(): Promise<
  { data: string; error?: never } | { data?: never; error: string }
> {
  const result = await exportWorkspaceConfig();
  if (result.error || typeof result.data !== "string") {
    const t = await getTranslations("SettingsPage.workspace");
    return { error: apiErrorMessage(result, t("exportFailed")) };
  }
  return { data: result.data };
}

export async function uploadWorkspaceLogoAction(
  formData: FormData
): Promise<{ error?: string }> {
  const file = formData.get("file");
  if (!(file instanceof File)) {
    throw new Error("uploadWorkspaceLogoAction expects a file under 'file'");
  }
  const result = await uploadWorkspaceLogo(file);
  if (result.error || !result.data) {
    const t = await getTranslations("SettingsPage.workspace");
    return { error: apiErrorMessage(result, t("logoUploadFailed")) };
  }
  // The switcher in the root layout draws the logo.
  revalidatePath("/", "layout");
  return {};
}

export async function deleteWorkspaceLogoAction(): Promise<{ error?: string }> {
  const result = await deleteWorkspaceLogo();
  if (result.error || !result.data) {
    const t = await getTranslations("SettingsPage.workspace");
    return { error: apiErrorMessage(result, t("logoRemoveFailed")) };
  }
  revalidatePath("/", "layout");
  return {};
}
