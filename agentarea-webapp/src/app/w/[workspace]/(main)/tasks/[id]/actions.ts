"use server";

import { client as serverClient } from "@/api/client/client.gen";
import {
  getTaskPolicySnapshotV1GovernanceTaskPolicySnapshotsTaskIdGet,
  getTaskSummaryV1AgentsAgentIdTasksTaskIdSummaryGet,
} from "@/api/client/sdk.gen";
import { readMcpInstance } from "@/app/w/[workspace]/(main)/connections/connection-item";
import { getAgent, listConnections } from "@/lib/api";
import { storedTool } from "@/lib/apps/mcp/tools";
import { BROWSER_VIEW_TOOL, browserActions } from "@/lib/task-browser";

/** A connection whose server is a browser a person can look into. */
export interface TaskBrowser {
  connectionId: string;
  name: string;
  /** A link can be opened in it in a page of its own. */
  opensLinks: boolean;
  /** Its logins can be kept from a task: a copy runs per task, and the viewer may edit it. */
  keepsLogin: boolean;
}

/** The browsers a task can use: its agent's, and those added for this run. */
export async function getTaskBrowsersAction(
  agentId: string,
  added: string[]
): Promise<TaskBrowser[]> {
  const [agent, connections] = await Promise.all([
    getAgent(agentId),
    listConnections("mcp"),
  ]);
  if (!agent.data || !connections.data) {
    console.error("Task browsers:", agent.error ?? connections.error);
    return [];
  }
  const used = new Set([
    ...added,
    ...(agent.data.tools?.flatMap((tool) =>
      tool.type === "connection" ? [tool.name] : []
    ) ?? []),
  ]);
  return connections.data.flatMap((item) => {
    const instance = used.has(item.id) ? readMcpInstance(item) : null;
    const tool = instance && storedTool(instance, BROWSER_VIEW_TOOL);
    if (!tool) return [];
    const actions = browserActions(tool.inputSchema);
    return {
      connectionId: item.id,
      name: item.name,
      opensLinks: actions.includes("new"),
      keepsLogin:
        actions.includes("keep") &&
        item.can_edit &&
        instance.json_spec?.per_task === true,
    };
  });
}

export async function getTaskPolicySnapshotAction(taskId: string) {
  const result =
    await getTaskPolicySnapshotV1GovernanceTaskPolicySnapshotsTaskIdGet({
      client: serverClient,
      path: { task_id: taskId },
    });
  return {
    data: result.data,
    error: result.error,
    status: result.response?.status,
  };
}

export async function getTaskSummaryAction(agentId: string, taskId: string) {
  const result = await getTaskSummaryV1AgentsAgentIdTasksTaskIdSummaryGet({
    client: serverClient,
    path: { agent_id: agentId, task_id: taskId },
  });
  return {
    data: result.data,
    error: result.error,
    status: result.response?.status,
  };
}
