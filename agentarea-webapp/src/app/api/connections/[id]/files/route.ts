import { NextRequest } from "next/server";
import { env } from "@/env";
import { formatApiError } from "@/lib/api-errors";
import { clientOriginHeaders } from "@/lib/client-origin";
import { getAuthToken } from "@/lib/getAuthToken";
import { resolveRequestWorkspaceSlug } from "@/lib/workspace-request";
import { fillWorkspace } from "@/lib/workspace-url";

const TAR = "application/x-tar";

/**
 * Adds to or deletes the files an MCP server keeps between runs, sent as
 * a tar. A route and not a server action: an archive may hold 40 MB, an
 * action's body 2.
 */
async function forward(
  request: NextRequest,
  { params }: { params: Promise<{ id: string }> }
) {
  // A cross-site form cannot send this type, or DELETE, without a preflight.
  const uploads = request.method !== "DELETE";
  if (uploads && request.headers.get("content-type") !== TAR) {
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
        ...clientOriginHeaders(request.headers),
        ...(token ? { Authorization: `Bearer ${token}` } : {}),
        ...(uploads ? { "Content-Type": TAR } : {}),
      },
      body: uploads ? await request.arrayBuffer() : undefined,
      cache: "no-store",
    });
    const headers = new Headers({ "Cache-Control": "no-store" });
    const type = response.headers.get("content-type");
    if (type) headers.set("content-type", type);
    return new Response(response.body, { status: response.status, headers });
  } catch (error) {
    console.error("Connection files proxy error:", error);
    return Response.json({ detail: formatApiError(error) }, { status: 500 });
  }
}

export const POST = forward;
export const DELETE = forward;
