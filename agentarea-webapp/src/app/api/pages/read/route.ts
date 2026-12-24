import { NextResponse } from "next/server";
import { formatApiError } from "@/lib/api-errors";
import { pageAnswer, zPageRead, type PageAnswer } from "@/lib/pages/live-page";
import { withViewerTools } from "@/lib/pages/viewer-tools";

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
    const { connector, tool, args } = asked.data;
    const { text, isError } = await withViewerTools(request, (call) =>
      call("tools_call_read", { connector, tool, arguments: args })
    );
    body = pageAnswer(text, isError);
  } catch (error) {
    console.error("A page's read failed", error);
    body = { ok: false, error: formatApiError(error) };
  }
  return NextResponse.json(body, { headers: { "Cache-Control": "no-store" } });
}
