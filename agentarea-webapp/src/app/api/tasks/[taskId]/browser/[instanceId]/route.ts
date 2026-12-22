import { NextResponse } from "next/server";
import { z } from "zod";
import { client as serverClient } from "@/api/client/client.gen";
import { keepTaskFilesV1ConnectionsConnectionIdFilesFromTaskTaskIdPost } from "@/api/client/sdk.gen";
import { formatApiError } from "@/lib/api-errors";
import { callMcpAppTool } from "@/lib/apps/mcp/proxy-client";
import {
  BROWSER_VIEW_TOOL,
  zBrowserAction,
  zBrowserState,
  type BrowserFrame,
} from "@/lib/task-browser";

const zPath = z.object({ taskId: z.uuid(), instanceId: z.uuid() });
const zBody = z.object({ action: zBrowserAction.optional() });

const NO_STORE = { headers: { "Cache-Control": "no-store" } };

/** The HTTP status a proxied call was refused with, wherever the client wrapped it. */
function refusedWith(error: unknown): number | undefined {
  for (let e = error; e instanceof Error; e = e.cause) {
    if ("status" in e && typeof e.status === "number") return e.status;
  }
  return undefined;
}

/**
 * The browser an agent uses in a task, for a person beside it: does what they
 * did, if anything, and answers with a picture of the page. `keep` also makes
 * the browser's logins those every later task starts with. Who may, and
 * whether the browser runs, the MCP proxy decides on every call.
 */
export async function POST(
  request: Request,
  { params }: { params: Promise<{ taskId: string; instanceId: string }> }
) {
  // A cross-site form cannot send this type without a preflight.
  if (!request.headers.get("content-type")?.startsWith("application/json")) {
    return NextResponse.json({ detail: "Expected JSON" }, { status: 415 });
  }
  const path = zPath.safeParse(await params);
  const body = zBody.safeParse(await request.json().catch(() => null));
  if (!path.success || !body.success) {
    return NextResponse.json({ detail: "Invalid request" }, { status: 400 });
  }
  const { taskId, instanceId } = path.data;
  try {
    const result = await callMcpAppTool(
      instanceId,
      BROWSER_VIEW_TOOL,
      body.data.action ? { action: body.data.action } : {},
      // Looking on starts no browser; opening an address in it does.
      { id: taskId, start: body.data.action?.type === "new" }
    );
    const text = result.content.find((part) => part.type === "text")?.text;
    if (result.isError || !text) {
      throw new Error(text || "The browser gave no answer");
    }
    const picture = result.content.find((part) => part.type === "image");
    const frame: BrowserFrame = {
      ...zBrowserState.parse(JSON.parse(text)),
      image: picture && `data:${picture.mimeType};base64,${picture.data}`,
    };
    if (frame.kept) {
      const kept =
        await keepTaskFilesV1ConnectionsConnectionIdFilesFromTaskTaskIdPost({
          client: serverClient,
          path: { connection_id: instanceId, task_id: taskId },
        });
      if (kept.error) {
        return NextResponse.json(
          { detail: formatApiError(kept.error) },
          { status: kept.response?.status ?? 502 }
        );
      }
    }
    return NextResponse.json(frame, NO_STORE);
  } catch (error) {
    const status = refusedWith(error);
    if (status === 409) {
      const closed: BrowserFrame = { open: false, pages: [] };
      return NextResponse.json(closed, NO_STORE);
    }
    console.error(`Browser of task ${taskId}:`, error);
    return NextResponse.json(
      { detail: formatApiError(error) },
      { status: status === 403 || status === 404 ? status : 502 }
    );
  }
}
