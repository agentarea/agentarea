import type { Metadata } from "next";
import AgentTriggersPage from "../settings/AgentTriggersPage";

export const metadata: Metadata = {
  title: "Agent Schedule",
};

export default function AgentSchedulePage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  return <AgentTriggersPage params={params} lane="automation" />;
}
