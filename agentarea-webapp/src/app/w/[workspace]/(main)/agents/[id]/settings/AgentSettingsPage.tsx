import { Suspense } from "react";
import { FormSkeleton } from "@/components/Skeleton";
import type { AgentFormSection } from "../../shared/AgentForm";
import AgentEditContent from "./AgentEditContent";

/** One part of the agent's settings, as its own page. */
export default async function AgentSettingsPage({
  params,
  sections,
}: {
  params: Promise<{ id: string }>;
  sections: AgentFormSection[];
}) {
  const { id } = await params;
  return (
    <Suspense fallback={<FormSkeleton className="p-4" />}>
      <AgentEditContent agentId={id} sections={sections} />
    </Suspense>
  );
}
