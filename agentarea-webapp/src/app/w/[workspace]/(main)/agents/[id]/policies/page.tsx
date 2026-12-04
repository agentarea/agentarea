import { Suspense } from "react";
import type { Metadata } from "next";
import { AdminOnlyState } from "@/components/AdminOnlyState";
import { getViewerCapabilities } from "@/lib/workspace-context";
import PoliciesSkeleton from "../../../policies/components/PoliciesSkeleton";
import { AgentPoliciesData } from "./AgentPoliciesData";

export const metadata: Metadata = {
  title: "Agent Policies",
};

interface AgentPoliciesPageProps {
  params: Promise<{
    id: string;
  }>;
}

export default async function AgentPoliciesPage({
  params,
}: AgentPoliciesPageProps) {
  const [{ id }, { canAdminister }] = await Promise.all([
    params,
    getViewerCapabilities(),
  ]);

  return (
    <div className="h-full overflow-auto px-4 py-5">
      {!canAdminister ? (
        <AdminOnlyState what="policies" />
      ) : (
        <Suspense fallback={<PoliciesSkeleton />}>
          <AgentPoliciesData agentRef={id} />
        </Suspense>
      )}
    </div>
  );
}
