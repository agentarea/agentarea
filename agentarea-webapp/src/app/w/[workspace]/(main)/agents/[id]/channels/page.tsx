import type { Metadata } from "next";
import AgentTriggersPage from "../settings/AgentTriggersPage";

export const metadata: Metadata = {
  title: "Agent Channels",
};

export default function AgentChannelsPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  return <AgentTriggersPage params={params} lane="channel" />;
}
