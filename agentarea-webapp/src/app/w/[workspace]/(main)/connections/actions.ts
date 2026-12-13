"use server";

import { revalidatePath } from "next/cache";
import type { ConnectionCreate } from "@/api/client/types.gen";
import { zConnectionCreate } from "@/api/client/zod.gen";
import { createConnection } from "@/lib/api";
import { requestWorkspacePath } from "@/lib/workspace-request";

/**
 * Make a connection of the kind given (ADR-0071): its name and description
 * at the top, the kind's own fields under `mcp` or `openapi`.
 */
export async function createConnectionAction(body: ConnectionCreate) {
  const parsed = zConnectionCreate.safeParse(body);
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
  const result = await createConnection(parsed.data);
  if (!result.error) {
    // The list is fresh when the form navigates to it.
    revalidatePath(await requestWorkspacePath("/connections"));
  }
  return result;
}
