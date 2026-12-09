"use server";

import type { CallToolResult } from "@modelcontextprotocol/client";
import { z } from "zod";
import {
  zGetMcpServerInstanceV1McpServerInstancesInstanceIdGetPath,
  zGetProjectAppV1ProjectsProjectIdAppsInstanceIdGetPath,
} from "@/api/client/zod.gen";
import { getFolderApp, getMCPServerInstance } from "@/lib/api";
import { apiErrorMessage } from "@/lib/api-errors";
import {
  callMcpAppTool,
  readMcpAppUiResource,
} from "@/lib/apps/mcp/proxy-client";
import {
  mcpAppEntries,
  mcpAppLinkArguments,
  resolveMcpAppTool,
  type McpAppCaller,
  type McpAppUiResource,
} from "@/lib/apps/mcp/tools";

// The actions return failures instead of throwing: production Next.js
// replaces a thrown server-action error with a generic message, and the reason
// (a governance denial, a tool the app may not call) is what the user needs.

const zInstanceId =
  zGetMcpServerInstanceV1McpServerInstancesInstanceIdGetPath.shape.instance_id;

const zProjectId =
  zGetProjectAppV1ProjectsProjectIdAppsInstanceIdGetPath.shape.project_id.optional();

const zToolArguments = z.record(z.string(), z.unknown());

const zAppToolCall = z.object({
  instanceId: zInstanceId,
  name: z.string().min(1),
  arguments: zToolArguments,
});

const zAppLink = z.object({
  instanceId: zInstanceId,
  toolName: z.string().min(1),
  params: z.record(z.string(), z.string()),
});

// An app opened in a folder (projectId) is read through the folder, which a
// folder guest reaches; the workspace's own connection routes refuse them.
async function loadInstance(instanceId: string, projectId?: string) {
  const result = projectId
    ? await getFolderApp(projectId, instanceId)
    : await getMCPServerInstance(instanceId);
  if (!result.data) {
    throw new Error(
      apiErrorMessage(result, "MCP connection could not be loaded")
    );
  }
  return result.data;
}

/**
 * As the MCP Apps host, this is where the visibility rules are enforced; the
 * proxy then applies access control and governance like it does for every
 * other MCP client.
 */
async function callAllowedTool(
  instanceId: string,
  name: string,
  args: Record<string, unknown>,
  caller: McpAppCaller,
  projectId?: string
): Promise<CallToolResult> {
  resolveMcpAppTool(await loadInstance(instanceId, projectId), name, caller);
  return callMcpAppTool(instanceId, name, args);
}

/** Start an app: call its entry tool with the arguments it was opened with. */
export async function startMcpAppAction(
  instanceId: string,
  toolName: string,
  args: Record<string, unknown>,
  projectId?: string
): Promise<
  { ok: true; result: CallToolResult } | { ok: false; error: string }
> {
  try {
    const id = zInstanceId.parse(instanceId);
    return {
      ok: true,
      result: await callAllowedTool(
        id,
        toolName,
        zToolArguments.parse(args),
        "host",
        zProjectId.parse(projectId)
      ),
    };
  } catch (error) {
    return {
      ok: false,
      error: error instanceof Error ? error.message : String(error),
    };
  }
}

export type OpenedMcpApp = {
  toolName: string;
  title: string;
  resource: McpAppUiResource;
  arguments: Record<string, unknown>;
};

/**
 * Resolve an app link from an open app into another UI of the same
 * connection: its resource and the arguments to start it with. Nothing is
 * called yet; the frame that renders the UI starts it.
 */
export async function openMcpAppLinkAction(
  instanceId: string,
  toolName: string,
  params: Record<string, string>,
  projectId?: string
): Promise<{ ok: true; app: OpenedMcpApp } | { ok: false; error: string }> {
  try {
    const link = zAppLink.parse({ instanceId, toolName, params });
    const instance = await loadInstance(
      link.instanceId,
      zProjectId.parse(projectId)
    );
    const tool = resolveMcpAppTool(instance, link.toolName, "link");
    const entry = mcpAppEntries([instance]).find(
      (candidate) => candidate.toolName === link.toolName
    );
    if (!entry) {
      throw new Error(`Tool "${link.toolName}" is not an MCP App entry point`);
    }
    return {
      ok: true,
      app: {
        toolName: entry.toolName,
        title: entry.title || entry.toolName,
        resource: await readMcpAppUiResource(
          link.instanceId,
          entry.resourceUri
        ),
        arguments: mcpAppLinkArguments(tool, link.params),
      },
    };
  } catch (error) {
    return {
      ok: false,
      error: error instanceof Error ? error.message : String(error),
    };
  }
}

/**
 * A tool call from an open app. A failure comes back as an MCP tool error, so
 * the app handles it like any other failed tool.
 */
export async function callMcpAppToolAction(
  instanceId: string,
  name: string,
  args: Record<string, unknown>,
  projectId?: string
): Promise<CallToolResult> {
  try {
    const call = zAppToolCall.parse({ instanceId, name, arguments: args });
    return await callAllowedTool(
      call.instanceId,
      call.name,
      call.arguments,
      "app",
      zProjectId.parse(projectId)
    );
  } catch (error) {
    return {
      isError: true,
      content: [
        {
          type: "text",
          text: error instanceof Error ? error.message : String(error),
        },
      ],
    };
  }
}

export type FolderBoard = {
  instanceId: string;
  toolName: string;
  title: string;
  resource: McpAppUiResource;
};

/**
 * The app a folder's overview shows first: the first of its connections with
 * an app that opens without input, read through the folder.
 */
export async function openFolderBoardAction(
  projectId: string,
  instanceIds: string[]
): Promise<
  { ok: true; board: FolderBoard | null } | { ok: false; error: string }
> {
  try {
    const folder =
      zGetProjectAppV1ProjectsProjectIdAppsInstanceIdGetPath.shape.project_id.parse(
        projectId
      );
    for (const raw of instanceIds) {
      const instanceId = zInstanceId.parse(raw);
      const app = await getFolderApp(folder, instanceId);
      if (!app.data) continue;
      const entry = mcpAppEntries([app.data]).find(
        (candidate) => candidate.standalone
      );
      if (!entry) continue;
      return {
        ok: true,
        board: {
          instanceId,
          toolName: entry.toolName,
          title: entry.title || entry.toolName,
          resource: await readMcpAppUiResource(instanceId, entry.resourceUri),
        },
      };
    }
    return { ok: true, board: null };
  } catch (error) {
    return {
      ok: false,
      error: error instanceof Error ? error.message : String(error),
    };
  }
}
