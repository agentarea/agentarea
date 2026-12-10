import { getTranslations } from "next-intl/server";
import EmptyState from "@/components/EmptyState";
import ChannelsScene from "@/components/illustrations/ChannelsScene";
import { listAgents } from "@/lib/api";
import { getTriggerLane } from "../../triggers/components/triggerDisplay";
import { triggerFeeds } from "../../triggers/components/triggerFeeds";
import { getTriggersCached } from "../../triggers/components/triggersData";
import TriggersTable from "../../triggers/components/TriggersTable";

/** The workspace's channels: stream triggers that carry a conversation. */
export default async function ChannelsContent() {
  const t = await getTranslations("ChannelsPage");
  const [triggers, agents] = await Promise.all([
    getTriggersCached(),
    listAgents(),
  ]);

  if (triggers.error) {
    return (
      <div className="flex h-64 items-center justify-center text-destructive">
        {t("loadFailed")}
      </div>
    );
  }

  const names = new Map((agents.data ?? []).map((a) => [a.id, a.name]));
  const feeds = await triggerFeeds(triggers.triggers);
  const channels = triggers.triggers
    .map((trigger) => {
      const feed = trigger.stream_id ? feeds.get(trigger.stream_id) : undefined;
      return {
        ...trigger,
        agent_name: names.get(trigger.agent_id),
        stream_name: feed?.name,
        platform_stream: feed?.platform,
        channel: feed?.channel,
        sources: feed?.sources,
      };
    })
    .filter((trigger) => getTriggerLane(trigger) === "channel");

  if (channels.length === 0) {
    return (
      <EmptyState
        title={t("empty")}
        visual={<ChannelsScene />}
        description={t("emptyDescription")}
        action={{ label: t("new"), href: "/channels/new" }}
      />
    );
  }

  return <TriggersTable triggers={channels} />;
}
