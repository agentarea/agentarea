import type { Metadata } from "next";
import AgentSettingsPage from "../settings/AgentSettingsPage";

export const metadata: Metadata = {
  title: "Agent Skills",
};

export default function AgentSkillsPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  return <AgentSettingsPage params={params} sections={["skills"]} />;
}
