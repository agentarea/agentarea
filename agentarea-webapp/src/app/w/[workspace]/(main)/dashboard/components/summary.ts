import type { Blockers, DashboardTask } from "@/api/client";
import { firstLine } from "./stopped";

/** An agent's latest task: what the dashboard says the agent is up to. */
export type AgentWork = {
  agentId: string;
  agentName: string | null;
  taskId: string;
  title: string;
  status: string;
  /** When it started, for a task still running; when it ended, otherwise. */
  at: string | null;
  running: boolean;
};

/**
 * One line per agent, by its latest task: those working now first, then the
 * most recent. The tasks that failed or stopped today come with the blockers,
 * as the API leaves them out of the recent ones.
 */
export function agentsWork(
  active: DashboardTask[],
  recent: DashboardTask[],
  { blocked_24h, failed_24h }: Pick<Blockers, "blocked_24h" | "failed_24h">
): AgentWork[] {
  const ofTask = (task: DashboardTask, running: boolean): AgentWork => ({
    agentId: task.agent_id,
    agentName: task.agent_name ?? null,
    taskId: task.task_id,
    title: task.title,
    status: task.status,
    at: running ? task.started_at : task.finished_at,
    running,
  });
  const ofEnded = (
    ended: (typeof blocked_24h)[number] | (typeof failed_24h)[number],
    status: string
  ): AgentWork => ({
    agentId: ended.agent_id,
    agentName: ended.agent_name ?? null,
    taskId: ended.task_id,
    // The API names a blocked task but gives only the error of a failed one.
    title:
      "description" in ended
        ? ended.description
        : (firstLine(ended.error) ?? ""),
    status,
    at: ended.occurred_at,
    running: false,
  });
  const all = [
    ...active.map((task) => ofTask(task, true)),
    ...recent.map((task) => ofTask(task, false)),
    ...blocked_24h.map((b) => ofEnded(b, "blocked")),
    ...failed_24h.map((b) => ofEnded(b, "failed")),
  ].sort(
    (a, b) =>
      Number(b.running) - Number(a.running) ||
      (b.at ? Date.parse(b.at) : 0) - (a.at ? Date.parse(a.at) : 0)
  );
  const seen = new Set<string>();
  return all.filter(({ agentId }) => {
    if (seen.has(agentId)) return false;
    seen.add(agentId);
    return true;
  });
}
