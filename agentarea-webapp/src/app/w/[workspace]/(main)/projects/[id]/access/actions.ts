"use server";

import { getTranslations } from "next-intl/server";
import { revalidatePath } from "next/cache";
import {
  grantFolderPermission,
  revokeFolderPermission,
  updateFolderPermission,
} from "@/lib/api";
import { apiErrorMessage } from "@/lib/api-errors";
import { requestWorkspacePath } from "@/lib/workspace-request";

type Role = "viewer" | "editor" | "manager";

async function refresh(projectId: string) {
  revalidatePath(await requestWorkspacePath(`/projects/${projectId}/access`));
}

export async function addFolderPermissionAction(
  projectId: string,
  subject: { id?: string; email?: string },
  role: Role
) {
  const result = await grantFolderPermission(projectId, { role, subject });
  if (result.error) {
    const t = await getTranslations("ProjectAccess");
    return { error: apiErrorMessage(result, t("addFailed")) };
  }
  await refresh(projectId);
  // 202: the person is not in the workspace yet, so they were invited.
  return { ok: true, invited: result.status === 202 };
}

export async function updateFolderPermissionAction(
  projectId: string,
  permissionId: string,
  role: Role
) {
  const result = await updateFolderPermission(projectId, permissionId, {
    role,
  });
  if (result.error) {
    const t = await getTranslations("ProjectAccess");
    return { error: apiErrorMessage(result, t("updateFailed")) };
  }
  await refresh(projectId);
  return { ok: true };
}

export async function removeFolderPermissionAction(
  projectId: string,
  permissionId: string
) {
  const result = await revokeFolderPermission(projectId, permissionId);
  if (result.error) {
    const t = await getTranslations("ProjectAccess");
    return { error: apiErrorMessage(result, t("removeFailed")) };
  }
  await refresh(projectId);
  return { ok: true };
}
