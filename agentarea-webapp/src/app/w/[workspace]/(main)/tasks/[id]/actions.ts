"use server";

import { client as serverClient } from "@/api/client/client.gen";
import {
  getTaskPolicySnapshotV1GovernanceTaskPolicySnapshotsTaskIdGet,
  getTaskSummaryV1AgentsAgentIdTasksTaskIdSummaryGet,
} from "@/api/client/sdk.gen";
import { getAgent, listMCPServerInstances } from "@/lib/api";
import { servesTool } from "@/lib/apps/mcp/tools";
import { BROWSER_VIEW_TOOL } from "@/lib/task-browser";

/** The connection whose browser the agent uses, or null when it has none. */
export async function getAgentBrowserAction(
  agentId: string
): Promise<string | null> {
  const [agent, instances] = await Promise.all([
    getAgent(agentId),
    listMCPServerInstances(),
  ]);
  if (!agent.data || !instances.data) {
    console.error("Agent browser:", agent.error ?? instances.error);
    return null;
  }
  const used = new Set(
    agent.data.tools?.flatMap((tool) =>
      tool.type === "connection" ? [tool.name] : []
    )
  );
  return (
    instances.data.find(
      (instance) =>
        used.has(instance.id) && servesTool(instance, BROWSER_VIEW_TOOL)
    )?.id ?? null
  );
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
