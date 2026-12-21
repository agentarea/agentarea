import { Suspense } from "react";
import { getAgent } from "@/lib/api";
import { requireApiData } from "@/lib/server-resource";
import AgentTriggers from "./AgentTriggers";

/** The agent's channels or schedules, as their own page. */
export default async function AgentTriggersPage({
  params,
  lane,
}: {
  params: Promise<{ id: string }>;
  lane: "channel" | "automation";
}) {
  const { id: ref } = await params;
  // The page is addressed by slug; triggers name the agent by its id.
  const agent = requireApiData(await getAgent(ref), "agent");
  return (
    <div className="h-full overflow-auto px-5 py-5">
      <Suspense fallback={null}>
        <AgentTriggers agentId={agent.id} lane={lane} />
      </Suspense>
    </div>
  );
}
