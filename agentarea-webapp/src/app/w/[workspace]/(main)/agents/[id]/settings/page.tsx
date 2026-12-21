import type { Metadata } from "next";
import AgentSettingsPage from "./AgentSettingsPage";

export const metadata: Metadata = {
  title: "Agent Role and Model",
};

export default function AgentRolePage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  return <AgentSettingsPage params={params} sections={["role"]} />;
}
