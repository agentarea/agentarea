import { env } from "@/env";
import { unreachableApiResponse } from "@/lib/api-errors";
import { clientOriginHeaders } from "@/lib/client-origin";
import { getAuthToken } from "@/lib/getAuthToken";
import { AGENTAREA_API_TIMEOUT } from "@/lib/server-timeouts";
import { fillWorkspace, isWorkspaceScoped } from "@/lib/workspace-url";
import type { CreateClientConfig } from "./client/client";

/**
 * Put the page's workspace into a `/v1/workspaces/{workspace}/...` URL; a
 * workspace-less endpoint goes out as generated. Outside a request scope
 * there is no page, so a workspace-scoped call fails instead of guessing.
 */
async function fillRequestWorkspace(url: string): Promise<string> {
  if (!isWorkspaceScoped(url)) return url;
  // Imported lazily: this module is also pulled into the browser bundle via
  // the generated client, and next/headers cannot be statically imported
  // there.
  const { getRequestWorkspaceSlug } = await import("@/lib/workspace-context");
  return fillWorkspace(url, await getRequestWorkspaceSlug());
}

async function addClientOrigin(request: Request) {
  try {
    const { headers } = await import("next/headers");
    const origin = clientOriginHeaders(await headers());
    for (const [name, value] of Object.entries(origin)) {
      request.headers.set(name, value);
    }
  } catch (error) {
    // Only the API's log loses by it, so the call goes out all the same.
    console.warn("[Server Client] No request to name the caller of:", error);
  }
}

async function addAuthToken(request: Request) {
  const url = request.url;
  const method = request.method;

  try {
    const authToken = await getAuthToken();
    if (authToken) {
      request.headers.set("Authorization", `Bearer ${authToken}`);
    } else {
      console.warn(
        `[Server Client] ${method} ${url} - No auth token available`
      );
    }
  } catch (error) {
    console.error(
      `[Server Client] ${method} ${url} - Error getting auth token:`,
      error
    );
  }
}

export const createClientConfig: CreateClientConfig = (config) => ({
  ...config,
  baseUrl: env.AGENTAREA_API_URL,
  fetch: async (input, init) => {
    if (typeof input !== "string") {
      throw new TypeError("The generated client passes its URL as a string");
    }
    const request = new Request(await fillRequestWorkspace(input), {
      ...init,
      signal: init?.signal ?? AbortSignal.timeout(AGENTAREA_API_TIMEOUT),
    });

    await addClientOrigin(request);
    await addAuthToken(request);

    let response: Response;
    try {
      response = await fetch(request);
    } catch (error) {
      const unreachable = unreachableApiResponse(error, AGENTAREA_API_TIMEOUT);
      if (!unreachable) throw error;
      console.error(
        `[Server Client] ${request.method} ${request.url} - no answer:`,
        error
      );
      return unreachable;
    }

    if (response.status === 403) {
      console.error("[Server Client] 403 Forbidden details:", {
        url: response.url,
        status: response.status,
        statusText: response.statusText,
      });
    }

    return response;
  },
});
