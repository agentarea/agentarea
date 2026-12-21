import { enrichTriggers } from "../../../triggers/components/triggerFeeds";
import { getTriggersCached } from "../../../triggers/components/triggersData";
import AgentTriggersView from "./AgentTriggersView";

/** The agent's channels or its schedules, as Automation lists them. */
export default async function AgentTriggers({
  agentId,
  lane,
}: {
  agentId: string;
  lane: "channel" | "automation";
}) {
  const result = await getTriggersCached();
  const own = result.error
    ? []
    : result.triggers.filter((trigger) => trigger.agent_id === agentId);
  return (
    <AgentTriggersView
      agentId={agentId}
      lane={lane}
      triggers={await enrichTriggers(own, new Map())}
      failed={Boolean(result.error)}
    />
  );
}
