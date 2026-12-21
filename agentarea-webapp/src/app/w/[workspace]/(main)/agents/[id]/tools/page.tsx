import type { Metadata } from "next";
import AgentSettingsPage from "../settings/AgentSettingsPage";

export const metadata: Metadata = {
  title: "Agent Tools",
};

export default function AgentToolsPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  return <AgentSettingsPage params={params} sections={["tools"]} />;
}
