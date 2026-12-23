"use server";

import { restoreAgentVersion } from "@/lib/api";

export async function restoreAgentVersionAction(
  agentId: string,
  number: number,
  skipMissing: boolean
) {
  return await restoreAgentVersion(agentId, number, skipMissing);
}
