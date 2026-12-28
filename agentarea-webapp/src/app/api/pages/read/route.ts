import { NextResponse } from "next/server";
import { formatApiError } from "@/lib/api-errors";
import {
  pageAnswer,
  WORKSPACE_SOURCE,
  zPageRead,
  type PageAnswer,
  type PageRead,
} from "@/lib/pages/live-page";
import { withViewerTools, withWorkspaceReads } from "@/lib/pages/viewer-tools";

async function read(
  request: Request,
  { connector, tool, args }: PageRead
): Promise<PageAnswer> {
  if (connector === WORKSPACE_SOURCE) {
    const { text, structured, isError } = await withWorkspaceReads(
      request,
      (_, call) => call(tool, args)
    );
    return isError
      ? { ok: false, error: text }
      : { ok: true, data: structured ?? JSON.parse(text) };
  }
  const { text, isError } = await withViewerTools(request, (call) =>
    call("tools_call_read", { connector, tool, arguments: args })
  );
  return pageAnswer(text, isError);
}

/**
 * Reads for a live page as the person looking at it; tools_call_read refuses a
 * tool that may change something. A route rather than a server action: a page
 * reads several things at once, and actions run one at a time.
 */
export async function POST(request: Request) {
  const asked = zPageRead.safeParse(await request.json().catch(() => null));
  if (!asked.success) {
    const body: PageAnswer = { ok: false, error: "Not a request of a page" };
    return NextResponse.json(body, { status: 400 });
  }
  let body: PageAnswer;
  try {
    body = await read(request, asked.data);
  } catch (error) {
    console.error("A page's read failed", error);
    body = { ok: false, error: formatApiError(error) };
  }
  return NextResponse.json(body, { headers: { "Cache-Control": "no-store" } });
}
