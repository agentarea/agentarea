import { NextRequest } from "next/server";
import { env } from "@/env";
import { formatApiError } from "@/lib/api-errors";
import { clientOriginHeaders } from "@/lib/client-origin";
import { getAuthToken } from "@/lib/getAuthToken";
import { resolveRequestWorkspaceSlug } from "@/lib/workspace-request";
import { fillWorkspace } from "@/lib/workspace-url";

export async function GET(
  request: NextRequest,
  { params }: { params: Promise<{ agentId: string; taskId: string }> }
) {
  const { agentId, taskId } = await params;

  try {
    const token = await getAuthToken();

    // Forward native SSE stream from backend.
    // NOTE: request the canonical no-trailing-slash path. The trailing-slash
    // variant 307-redirects to this one, and undici throws `TypeError: fetch
    // failed` when it follows a redirect into a long-lived event-stream body.
    const backendUrl = env.AGENTAREA_API_URL;
    const eventsUrl = fillWorkspace(
      `${backendUrl}/v1/workspaces/{workspace}/agents/${agentId}/tasks/${taskId}/events/stream`,
      resolveRequestWorkspaceSlug(request)
    );

    const headers: Record<string, string> = {
      ...clientOriginHeaders(request.headers),
      Accept: "text/event-stream",
    };

    if (token) {
      headers["Authorization"] = `Bearer ${token}`;
    }

    // EventSource reconnects with the last `id:` it saw; forwarding it lets
    // the backend resume after that event instead of replaying the history.
    // A view opening the stream again for a new run names it in the query,
    // which EventSource can set where it cannot set a header.
    const lastEventId =
      request.headers.get("last-event-id") ??
      request.nextUrl.searchParams.get("last_event_id");
    if (lastEventId) {
      headers["Last-Event-ID"] = lastEventId;
    }

    const response = await fetch(eventsUrl, {
      method: "GET",
      headers,
    });

    if (!response.ok) {
      return new Response(`Backend SSE error: ${response.status}`, {
        status: response.status,
      });
    }

    // Create a readable stream that forwards the SSE data
    const stream = new ReadableStream({
      start(controller) {
        const reader = response.body?.getReader();
        if (!reader) {
          controller.close();
          return;
        }

        const pump = async () => {
          try {
            while (true) {
              const { done, value } = await reader.read();
              if (done) {
                controller.close();
                break;
              }
              controller.enqueue(value);
            }
          } catch (error) {
            console.error("SSE events stream error:", error);
            controller.error(error);
          }
        };

        pump();
      },
    });

    return new Response(stream, {
      headers: {
        "Content-Type": "text/event-stream",
        "Cache-Control": "no-cache",
        Connection: "keep-alive",
        "Access-Control-Allow-Origin": "*",
        "Access-Control-Allow-Headers": "Cache-Control",
      },
    });
  } catch (error) {
    console.error("SSE events proxy error:", error);
    return new Response(`SSE events proxy error: ${formatApiError(error)}`, {
      status: 500,
    });
  }
}
