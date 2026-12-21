import type { Metadata } from "next";
import AgentSettingsPage from "../settings/AgentSettingsPage";

export const metadata: Metadata = {
  title: "Agent Team",
};

export default function AgentTeamPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  return <AgentSettingsPage params={params} sections={["team"]} />;
}
