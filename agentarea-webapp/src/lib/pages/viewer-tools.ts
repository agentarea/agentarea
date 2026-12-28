import "server-only";
import {
  Client,
  StreamableHTTPClientTransport,
} from "@modelcontextprotocol/client";
import { env } from "@/env";
import { getAuthToken } from "@/lib/getAuthToken";
import { WORKSPACE_REFERENCE_HEADER } from "@/lib/workspaces";

const TIMEOUT_MS = 60_000;

/** What of the workspace itself a page may read: its work, not its rules, people or keys. */
const WORKSPACE_TOOLSETS =
  "agents,runs,task_definitions,projects,triggers,streams,stream_events,inbox";

/** Calls one of the platform's own tools; what it said, and whether it failed. */
export type CallTool = (
  name: string,
  args: Record<string, unknown>
) => Promise<{ text: string; structured?: unknown; isError: boolean }>;

/**
 * The platform's connector tools as the person who sent `request`: their
 * access, the workspace's policies and the audit log apply. The workspace
 * comes in the header alone, which another site cannot set on a request.
 */
export function withViewerTools<T>(
  request: Request,
  run: (call: CallTool) => Promise<T>
): Promise<T> {
  return withPlatform(request, "tools", (_, call) => run(call));
}

/**
 * The tools that read the workspace itself, as `withViewerTools`; `call`
 * refuses any that is not marked read-only.
 */
export function withWorkspaceReads<T>(
  request: Request,
  run: (readable: string[], call: CallTool) => Promise<T>
): Promise<T> {
  return withPlatform(request, WORKSPACE_TOOLSETS, async (client, call) => {
    const { tools } = await client.listTools();
    const readable = tools
      .filter((tool) => tool.annotations?.readOnlyHint === true)
      .map((tool) => tool.name);
    return run(readable, async (name, args) => {
      if (!readable.includes(name)) {
        throw new Error(`AgentArea has no tool ${name} that only reads`);
      }
      return call(name, args);
    });
  });
}

async function withPlatform<T>(
  request: Request,
  toolsets: string,
  run: (client: Client, call: CallTool) => Promise<T>
): Promise<T> {
  const slug = request.headers.get(WORKSPACE_REFERENCE_HEADER);
  if (!slug) throw new Error("The request names no workspace");
  const token = await getAuthToken();
  if (!token) throw new Error("Sign in first");

  const signal = AbortSignal.any([
    request.signal,
    AbortSignal.timeout(TIMEOUT_MS),
  ]);
  const options = { timeout: TIMEOUT_MS, signal };
  const client = new Client({ name: "AgentArea pages", version: "0.1.0" });
  const url = new URL(
    `${env.AGENTAREA_API_URL.replace(/\/+$/, "")}/mcp/w/${encodeURIComponent(slug)}?toolsets=${toolsets}`
  );
  try {
    await client.connect(
      new StreamableHTTPClientTransport(url, {
        requestInit: { headers: { Authorization: `Bearer ${token}` } },
      }),
      options
    );
    return await run(client, async (name, args) => {
      const result = await client.callTool({ name, arguments: args }, options);
      const text = result.content
        .map((block) => (block.type === "text" ? block.text : ""))
        .join("\n");
      return {
        text,
        structured: result.structuredContent,
        isError: result.isError === true,
      };
    });
  } finally {
    await client.close();
  }
}
