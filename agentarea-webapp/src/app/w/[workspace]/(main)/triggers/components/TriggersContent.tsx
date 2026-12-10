import { getTranslations } from "next-intl/server";
import { ArrowUpRight } from "lucide-react";
import type { AgentResponse } from "@/api/client/types.gen";
import WorkspaceLink from "@/components/WorkspaceLink";
import { listAgents } from "@/lib/api";
import { getTriggerLane } from "./triggerDisplay";
import { triggerFeeds } from "./triggerFeeds";
import { getTriggersCached } from "./triggersData";
import TriggersList from "./TriggersList";

interface TriggersContentProps {
  viewMode: "grid" | "table";
  searchQuery: string;
  groupBy: "channel" | "none";
}

export default async function TriggersContent({
  viewMode,
  searchQuery,
  groupBy,
}: TriggersContentProps) {
  const t = await getTranslations("TriggersPage");

  const [triggersResult, agentsResponse] = await Promise.all([
    getTriggersCached(),
    listAgents(),
  ]);

  if (triggersResult.error) {
    return (
      <div className="flex h-64 items-center justify-center text-destructive">
        {t("error.loadFailed")}
      </div>
    );
  }

  const triggers = triggersResult.triggers;
  const feeds = await triggerFeeds(triggers);
  const agents: AgentResponse[] = agentsResponse.data ?? [];

  // Build agent name lookup
  const agentMap = new Map(agents.map((a) => [a.id, a.name]));

  // Enrich triggers with agent names
  // A stream trigger is named by what feeds its stream, as the Events pages
  // name each source.
  const enrichedTriggers = triggers.map((trigger) => {
    const feed = trigger.stream_id ? feeds.get(trigger.stream_id) : undefined;
    return {
      ...trigger,
      agent_name: agentMap.get(trigger.agent_id) || "Unknown Agent",
      stream_name: feed?.name,
      platform_stream: feed?.platform,
      channel: feed?.channel,
      sources: feed?.sources,
    };
  });

  // A channel's trigger is listed in Channels; here it is a link there.
  const automations = enrichedTriggers.filter(
    (trigger) => getTriggerLane(trigger) !== "channel"
  );
  const channels = enrichedTriggers.length - automations.length;

  // Filter triggers based on search query
  const filteredTriggers = searchQuery.trim()
    ? automations.filter(
        (trigger) =>
          trigger.name.toLowerCase().includes(searchQuery.toLowerCase()) ||
          trigger.sources?.some((s) =>
            s.name.toLowerCase().includes(searchQuery.toLowerCase())
          ) ||
          (trigger.agent_name &&
            trigger.agent_name
              .toLowerCase()
              .includes(searchQuery.toLowerCase()))
      )
    : automations;

  return (
    <>
      <TriggersList
        triggers={filteredTriggers}
        totalCount={automations.length}
        viewMode={viewMode}
        searchQuery={searchQuery}
        groupBy={groupBy}
      />
      {channels > 0 && (
        <WorkspaceLink
          href="/channels"
          className="mt-4 inline-flex items-center gap-1 text-[13px] text-muted-foreground hover:text-foreground hover:underline"
        >
          {t("channelsElsewhere", { count: channels })}
          <ArrowUpRight className="h-3.5 w-3.5" />
        </WorkspaceLink>
      )}
    </>
  );
}
