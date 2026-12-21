import { useTranslations } from "next-intl";
import { AgentAvatar } from "@/components/AgentAvatar";
import { BundleBadge } from "@/components/BundleBadge";
import { Card } from "@/components/ui/card";
import { HoverLink } from "@/components/ui/hover-link";
import Link from "@/components/WorkspaceLink";
import { cn } from "@/lib/utils";
import { Agent, agentPath } from "@/types";
import { AgentToolIcon } from "@/utils/agentToolIcons";
import { AgentInbound } from "./AgentInbound";
import { AgentLastTask, type LastTask } from "./AgentLastTask";
import { AgentModel } from "./AgentModel";
import { AgentConnections } from "./AgentToolIcons";
import type { AgentInbound as Inbound } from "./inbound";

type AgentCardProps = {
  agent: Agent & {
    last_task?: LastTask | null;
    tool_icons?: AgentToolIcon[];
    inbound?: Inbound;
  };
};

/** Lifts a hover target over the card-wide link, so its hint can show. */
const ABOVE_LINK = "relative z-30";

export default function AgentCard({ agent }: AgentCardProps) {
  const t = useTranslations("AgentsPage");
  return (
    <div className="block h-full">
      <Card
        className={cn(
          "group relative flex h-full cursor-pointer flex-col justify-between overflow-hidden p-0 transition-[box-shadow,border-color,background-color,transform] duration-300",
          "border border-zinc-200 dark:border-zinc-800",
          "bg-white dark:bg-zinc-900",
          "hover:shadow-lg hover:shadow-zinc-200/50 dark:hover:shadow-zinc-950/50",
          "hover:border-primary/20 dark:hover:border-primary/40",
          "hover:bg-white dark:hover:bg-zinc-800",
          "hover:-translate-y-0.5",
          "active:scale-[0.99]"
        )}
      >
        {/* The whole card opens the agent; links inside it sit above this one. */}
        <Link
          href={agentPath(agent)}
          aria-label={agent.name}
          className="absolute inset-0 z-20 rounded-[inherit] focus-visible:outline focus-visible:outline-2 focus-visible:outline-ring"
        />
        <div
          className="pointer-events-none absolute inset-0 opacity-[0.015] dark:opacity-[0.03]"
          style={{
            backgroundImage: `repeating-linear-gradient(
                -45deg,
                currentColor,
                currentColor 1px,
                transparent 1px,
                transparent 10px
              )`,
          }}
        />

        <div className="relative flex h-full flex-col justify-between">
          <div className="flex flex-col gap-2.5 px-[16px] py-[16px] md:px-[20px] lg:px-[24px]">
            <div className="flex min-w-0 items-center gap-2">
              <AgentAvatar
                agent={{ id: agent.id, name: agent.name }}
                size="sm"
              />
              <h3 className="min-w-0 truncate text-[15px] font-medium leading-tight tracking-tight text-zinc-900 transition-colors duration-300 group-hover:text-primary dark:text-zinc-100 dark:group-hover:text-zinc-50">
                {agent.name}
              </h3>
              {agent.bundle && (
                <BundleBadge
                  label={agent.bundle}
                  title={`${t("fromBundle", { name: agent.bundle })}\n${t("fromBundleHint")}`}
                  className="max-w-[120px]"
                  wrapperClassName={cn("ml-auto shrink-0", ABOVE_LINK)}
                />
              )}
            </div>
            {/* Two lines always, so cards in a row keep one height. */}
            <p className="line-clamp-2 min-h-[2lh] text-[13px] leading-snug text-muted-foreground">
              {agent.description || "—"}
            </p>
            <div className="flex min-w-0 flex-wrap items-center gap-x-4 gap-y-1.5 text-sm text-muted-foreground">
              <span className={cn("min-w-0", ABOVE_LINK)}>
                <AgentModel agent={agent} />
              </span>
              <span className={ABOVE_LINK}>
                <AgentLastTask task={agent.last_task ?? null} />
              </span>
              <span className={ABOVE_LINK}>
                <AgentInbound inbound={agent.inbound} />
              </span>
              {agent.a2ui_enabled && (
                <span className="rounded-full bg-blue-100 px-2 py-0.5 text-[10px] font-medium text-blue-700 dark:bg-blue-900/40 dark:text-blue-300">
                  A2UI
                </span>
              )}
            </div>
          </div>

          <div
            className={cn(
              "relative overflow-hidden border-t",
              "border-zinc-200/60 dark:border-zinc-700/60",
              "pl-[16px] pr-[8px] py-[10px] md:pl-[20px] md:pr-[10px] lg:pl-[24px] lg:pr-[10px]",
              "transition-colors duration-500"
            )}
          >
            <div className="pointer-events-none absolute inset-0 bg-white opacity-0 transition-opacity duration-300 group-hover:opacity-100 dark:bg-zinc-800" />
            <div className="relative z-10 flex items-center justify-between">
              <span className={ABOVE_LINK}>
                <AgentConnections
                  tools={agent.tool_icons ?? []}
                  maxDisplay={5}
                />
              </span>
              <HoverLink text="View agent" />
            </div>
          </div>
        </div>
      </Card>
    </div>
  );
}
