import { NextResponse } from "next/server";
import { z } from "zod";
import { formatApiError } from "@/lib/api-errors";
import { limiter } from "@/lib/pages/limiter";
import {
  WORKSPACE_SOURCE,
  zPageAsks,
  type PageAnswer,
  type PageConnection,
} from "@/lib/pages/live-page";
import {
  withViewerTools,
  withWorkspaceReads,
  type CallTool,
} from "@/lib/pages/viewer-tools";

const zFound = z.object({
  results: z.array(
    z.object({
      connector_id: z.string(),
      connector: z.string(),
      tool: z.string(),
      call_with: z.string(),
    })
  ),
});

/**
 * The connection a page calls `declared`, with those of `tools` that only read;
 * null when there is none, or several of that name. Each tool is searched on
 * its own: a query of several names ranks every tool that shares a word with
 * any of them, and an answer has a limit.
 */
async function connectionOf(
  declared: string,
  tools: string[],
  search: (tool: string) => ReturnType<CallTool>
): Promise<PageConnection | null> {
  const found = await Promise.all(
    tools.map(async (tool) => {
      const { text, isError } = await search(tool);
      if (isError) throw new Error(text);
      return zFound
        .parse(JSON.parse(text))
        .results.filter(
          (result) =>
            result.tool === tool && result.call_with === "tools_call_read"
        );
    })
  );
  const results = found.flat();
  if (new Set(results.map((result) => result.connector_id)).size !== 1) {
    return null;
  }
  return {
    declared,
    id: results[0].connector_id,
    name: results[0].connector,
    tools: [...new Set(results.map((result) => result.tool))].sort(),
  };
}

/** The workspace itself, with those of `tools` that only read; null when none does. */
async function workspaceOf(
  request: Request,
  tools: string[]
): Promise<PageConnection | null> {
  const found = await withWorkspaceReads(request, async (readable) =>
    tools.filter((tool) => readable.includes(tool)).sort()
  );
  return found.length === 0
    ? null
    : {
        declared: WORKSPACE_SOURCE,
        id: WORKSPACE_SOURCE,
        name: "AgentArea",
        tools: found,
      };
}

/**
 * The connections behind the names a page declared, as the person looking at
 * it reaches them: what they are asked to allow is the connection's own name,
 * never the page's words. A name that is nothing to them is left out.
 */
export async function POST(request: Request) {
  const asks = zPageAsks.safeParse(await request.json().catch(() => null));
  if (!asks.success) {
    const body: PageAnswer = { ok: false, error: "Not a request of a page" };
    return NextResponse.json(body, { status: 400 });
  }
  const { reads, connections = {} } = asks.data;
  let body: PageAnswer;
  try {
    const data = await withViewerTools(request, async (call) => {
      const limited = limiter(6, Infinity);
      return Promise.all(
        Object.entries(reads).map(([declared, tools]) =>
          (declared === WORKSPACE_SOURCE
            ? workspaceOf(request, [...new Set(tools)])
            : connectionOf(declared, [...new Set(tools)], (tool) =>
                limited(() =>
                  call("tools_search", {
                    connector: connections[declared] ?? declared,
                    query: tool,
                    limit: 50,
                  })
                )
              )
          ).catch((error) => {
            // The others still work; each read of this one says it is not there.
            console.error(`A page's connection ${declared} failed`, error);
            return null;
          })
        )
      );
    });
    body = { ok: true, data: data.filter((found) => found !== null) };
  } catch (error) {
    console.error("A page's connections could not be read", error);
    body = { ok: false, error: formatApiError(error) };
  }
  return NextResponse.json(body, { headers: { "Cache-Control": "no-store" } });
}
