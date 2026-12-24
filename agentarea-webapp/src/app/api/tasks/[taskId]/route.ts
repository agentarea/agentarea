import { NextResponse } from "next/server";
import { getTask } from "@/lib/api";
import { formatApiError } from "@/lib/api-errors";

/** One task, for the panel that opens it beside any page. */
export async function GET(
  _request: Request,
  { params }: { params: Promise<{ taskId: string }> }
) {
  const { taskId } = await params;
  const result = await getTask(taskId);
  if (result.data) {
    return NextResponse.json(result.data, {
      headers: { "Cache-Control": "no-store" },
    });
  }
  const status = result.status ?? 502;
  if (status !== 403 && status !== 404) {
    console.error(`Task ${taskId} (${status}): ${formatApiError(result.error)}`);
  }
  return NextResponse.json(
    { detail: formatApiError(result.error) },
    { status: status === 403 ? 404 : status }
  );
}
