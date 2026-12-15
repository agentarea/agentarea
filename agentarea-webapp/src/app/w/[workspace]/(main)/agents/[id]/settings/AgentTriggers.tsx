import { enrichTriggers } from "../../../triggers/components/triggerFeeds";
import { getTriggersCached } from "../../../triggers/components/triggersData";
import AgentTriggersView from "./AgentTriggersView";

/** The agent's schedules and channels, as Automation lists them. */
export default async function AgentTriggers({ agentId }: { agentId: string }) {
  const result = await getTriggersCached();
  const own = result.error
    ? []
    : result.triggers.filter((trigger) => trigger.agent_id === agentId);
  return (
    <AgentTriggersView
      agentId={agentId}
      triggers={await enrichTriggers(own, new Map())}
      failed={Boolean(result.error)}
    />
  );
}
