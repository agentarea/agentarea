import "server-only";
import {
  Client,
  StreamableHTTPClientTransport,
} from "@modelcontextprotocol/client";
import { env } from "@/env";
import { getAuthToken } from "@/lib/getAuthToken";
import { WORKSPACE_REFERENCE_HEADER } from "@/lib/workspaces";

const TIMEOUT_MS = 60_000;

/** Calls one of the platform's own tools; what it said, and whether it failed. */
export type CallTool = (
  name: string,
  args: Record<string, unknown>
) => Promise<{ text: string; isError: boolean }>;

/**
 * The platform's connector tools as the person who sent `request`: their
 * access, the workspace's policies and the audit log apply. The workspace
 * comes in the header alone, which another site cannot set on a request.
 */
export async function withViewerTools<T>(
  request: Request,
  run: (call: CallTool) => Promise<T>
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
    `${env.AGENTAREA_API_URL.replace(/\/+$/, "")}/mcp/w/${encodeURIComponent(slug)}?toolsets=tools`
  );
  try {
    await client.connect(
      new StreamableHTTPClientTransport(url, {
        requestInit: { headers: { Authorization: `Bearer ${token}` } },
      }),
      options
    );
    return await run(async (name, args) => {
      const result = await client.callTool({ name, arguments: args }, options);
      const text = result.content
        .map((block) => (block.type === "text" ? block.text : ""))
        .join("\n");
      return { text, isError: result.isError === true };
    });
  } finally {
    await client.close();
  }
}
