import type { ConnectionsToolPolicies } from "@/api/client/types.gen";

/** What the workspace does with one connection tool whatever the agent's own settings say. */
export interface WorkspaceToolVerdict {
  effective: "approval" | "deny";
  reason: string | null;
}

/** Connection id → tool name → verdict; tools the workspace allows are absent. */
export type WorkspaceToolVerdicts = Record<
  string,
  Record<string, WorkspaceToolVerdict>
>;

/** The workspace's verdicts the agent editor shows beside each attached server's tools. */
export function workspaceToolVerdicts(
  policies: ConnectionsToolPolicies
): WorkspaceToolVerdicts {
  const verdicts: WorkspaceToolVerdicts = {};
  for (const connection of policies.connections) {
    const tools: Record<string, WorkspaceToolVerdict> = {};
    for (const tool of connection.tools) {
      if (tool.effective === "allow") continue;
      tools[tool.name] = {
        effective: tool.effective,
        reason: tool.reason ?? null,
      };
    }
    if (Object.keys(tools).length) verdicts[connection.connection_id] = tools;
  }
  return verdicts;
}
