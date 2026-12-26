"use server";

import { getTranslations } from "next-intl/server";
import { revalidatePath } from "next/cache";
import { zDataplaneJoinTokenCreate } from "@/api/client/zod.gen";
import { createDataplaneJoinToken, revokeDataplane } from "@/lib/api";
import { apiErrorMessage } from "@/lib/api-errors";
import { getServerSession } from "@/lib/ory";
import { requestWorkspacePath } from "@/lib/workspace-request";

const TOKEN_LIFETIME_MS = 24 * 60 * 60 * 1000;

export interface MachineToken {
  id: string;
  token: string;
  expiresAt: string;
  /** The person who asked for it, whose sign-in the machine's command sets up. */
  userId: string;
}

/** A join token for one machine, good for a day. */
export async function createMachineTokenAction(
  name: string
): Promise<{ ok: true; token: MachineToken } | { ok: false; message: string }> {
  const t = await getTranslations("Infrastructure.machines.form");
  const expiresAt = new Date(Date.now() + TOKEN_LIFETIME_MS).toISOString();
  const parsed = zDataplaneJoinTokenCreate.safeParse({
    name: name.trim(),
    max_uses: 1,
    expires_at: expiresAt,
  });
  if (!parsed.success) {
    return {
      ok: false,
      message: parsed.error.issues[0]?.message ?? t("failed"),
    };
  }
  const userId = (await getServerSession())?.identity?.id;
  if (!userId) return { ok: false, message: t("failed") };
  const result = await createDataplaneJoinToken(parsed.data);
  if (result.error || !result.data) {
    return { ok: false, message: apiErrorMessage(result, t("failed")) };
  }
  const { id, token } = result.data;
  return { ok: true, token: { id, token, expiresAt, userId } };
}

export async function revokeMachineAction(
  machineId: string
): Promise<{ ok: true } | { ok: false; message: string }> {
  const t = await getTranslations("Infrastructure.machines.revoke");
  const result = await revokeDataplane(machineId);
  if (result.error) {
    return { ok: false, message: apiErrorMessage(result, t("failed")) };
  }
  revalidatePath(await requestWorkspacePath("/infrastructure"));
  return { ok: true };
}
