import { getTranslations } from "next-intl/server";
import type { AgentResponse, TaskResponse } from "@/api/client/types.gen";
import { getAgents } from "@/components/actions";
import { listAgentTasks } from "@/lib/api";
import { apiErrorMessage } from "@/lib/api-errors";
import { loadRunOptions } from "@/lib/run-options";
import { chatAgents } from "./AgentChatList";
import { TeamChat, type TeamChatTask } from "./TeamChat";
import { TEAM_CHAT_PARAMETER } from "./teamChatParameter";

/** The chat with one agent: the conversation the viewer already has with it,
 * or a composer that starts it. */
export async function TeamChatData({ agentId }: { agentId?: string }) {
  const [t, { data, error }] = await Promise.all([
    getTranslations("TeamPage"),
    getAgents(),
  ]);
  if (error) {
    return (
      <p className="p-4 text-body text-destructive">
        {apiErrorMessage({ error }, t("chatsLoadFailed"))}
      </p>
    );
  }
  const agents = chatAgents(
    ((data as AgentResponse[] | undefined) ?? []) as AgentResponse[]
  );
  const agent =
    agents.find((item) => item.id === agentId || item.slug === agentId) ??
    agents[0];
  if (!agent) {
    return (
      <div className="flex h-full items-center justify-center p-6">
        <p className="text-body text-muted-foreground">{t("chatsEmpty")}</p>
      </div>
    );
  }

  const [tasksRes, runOptions] = await Promise.all([
    listAgentTasks(agent.id, { limit: 1000 }),
    loadRunOptions(),
  ]);
  if (tasksRes.error) {
    return (
      <p className="p-4 text-body text-destructive">
        {apiErrorMessage(tasksRes, t("chatLoadFailed"))}
      </p>
    );
  }
  // Whose conversation it is is known only in the browser, so every chat
  // with this agent goes down and the client picks the viewer's own.
  const chats: TeamChatTask[] = ((tasksRes.data as TaskResponse[]) ?? [])
    .filter((task) => task.parameters?.[TEAM_CHAT_PARAMETER] === true)
    .sort((a, b) => (b.created_at ?? "").localeCompare(a.created_at ?? ""))
    .map((task) => ({
      id: task.id,
      agent_id: task.agent_id,
      description: task.description,
      status: task.status,
      created_at: task.created_at,
      created_by: task.created_by ?? null,
    }));

  const icon = (agent as AgentResponse & { icon?: string | null }).icon;
  return (
    <TeamChat
      key={agent.id}
      agent={{
        id: agent.id,
        name: agent.name,
        description: agent.description,
        icon: icon ?? null,
        modelId: agent.model_id ?? null,
        client: agent.client ?? null,
      }}
      chats={chats}
      runOptions={runOptions}
    />
  );
}
