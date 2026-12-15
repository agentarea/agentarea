import { getTranslations } from "next-intl/server";
import type { AgentResponse } from "@/api/client/types.gen";
import { getAgents } from "@/components/actions";
import { AgentAvatar } from "@/components/AgentAvatar";
import Link from "@/components/WorkspaceLink";
import { apiErrorMessage } from "@/lib/api-errors";
import { cn } from "@/lib/utils";

/** The agents the viewer may write to, in the order the chat picks them:
 * the workspace's AgentArea agent first. */
export function chatAgents(agents: AgentResponse[]): AgentResponse[] {
  const runnable = agents.filter((agent) => agent.can_invoke);
  return [
    ...runnable.filter((agent) => agent.is_platform),
    ...runnable.filter((agent) => !agent.is_platform),
  ];
}

/** The column of agents beside the chat, as a messenger lists its chats. */
export async function AgentChatList({ selectedId }: { selectedId?: string }) {
  const [t, { data, error }] = await Promise.all([
    getTranslations("TeamPage"),
    getAgents(),
  ]);
  if (error) {
    return (
      <p className="p-4 text-sm text-destructive">
        {apiErrorMessage({ error }, t("chatsLoadFailed"))}
      </p>
    );
  }
  const agents = chatAgents((data as AgentResponse[] | undefined) ?? []);
  const active = selectedId ?? agents[0]?.id;
  if (!agents.length) {
    return (
      <p className="p-4 text-sm text-muted-foreground">{t("chatsEmpty")}</p>
    );
  }
  return (
    <nav aria-label={t("chats")} className="flex flex-col gap-0.5 p-2">
      {agents.map((agent) => (
        <Link
          key={agent.id}
          href={`/team?agent=${agent.id}`}
          data-active={agent.id === active || agent.slug === active}
          aria-current={agent.id === active ? "page" : undefined}
          className={cn(
            "flex min-w-0 items-center gap-3 rounded-md px-2.5 py-2 text-left",
            "hover:bg-muted data-[active=true]:bg-zinc-200/80 dark:data-[active=true]:bg-zinc-700/50"
          )}
        >
          <AgentAvatar agent={agent} size="md" className="shrink-0" />
          <span className="min-w-0 flex-1">
            <span className="block truncate text-sm font-medium">
              {agent.name}
            </span>
            {agent.description && (
              <span className="block truncate text-xs text-muted-foreground">
                {agent.description}
              </span>
            )}
          </span>
        </Link>
      ))}
    </nav>
  );
}
