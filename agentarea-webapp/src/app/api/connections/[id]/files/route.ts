import { NextRequest } from "next/server";
import { env } from "@/env";
import { formatApiError } from "@/lib/api-errors";
import { getAuthToken } from "@/lib/getAuthToken";
import { resolveRequestWorkspaceSlug } from "@/lib/workspace-request";
import { fillWorkspace } from "@/lib/workspace-url";

const TAR = "application/x-tar";

/**
 * The files an MCP server keeps between runs, as a tar. A route and not a
 * server action: an archive may hold 40 MB, an action's body 2.
 */
async function forward(
  request: NextRequest,
  { params }: { params: Promise<{ id: string }> }
) {
  // A cross-site form cannot send this type without a preflight.
  if (request.method !== "GET" && request.headers.get("content-type") !== TAR) {
    return Response.json({ detail: "Expected a tar archive" }, { status: 415 });
  }
  try {
    const { id } = await params;
    const token = await getAuthToken();
    const url = fillWorkspace(
      `${env.AGENTAREA_API_URL}/v1/workspaces/{workspace}/connections/${encodeURIComponent(id)}/files`,
      resolveRequestWorkspaceSlug(request)
    );
    const response = await fetch(url, {
      method: request.method,
      headers: {
        ...(token ? { Authorization: `Bearer ${token}` } : {}),
        ...(request.method === "GET" ? {} : { "Content-Type": TAR }),
      },
      body: request.method === "GET" ? undefined : await request.arrayBuffer(),
      cache: "no-store",
    });
    const headers = new Headers({ "Cache-Control": "no-store" });
    for (const name of ["content-type", "content-disposition"]) {
      const value = response.headers.get(name);
      if (value) headers.set(name, value);
    }
    return new Response(response.body, { status: response.status, headers });
  } catch (error) {
    console.error("Connection files proxy error:", error);
    return Response.json({ detail: formatApiError(error) }, { status: 500 });
  }
}

export const GET = forward;
export const PUT = forward;
