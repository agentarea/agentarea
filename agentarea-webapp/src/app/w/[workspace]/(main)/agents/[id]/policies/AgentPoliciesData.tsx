import { getTranslations } from "next-intl/server";
import { notFound } from "next/navigation";
import RetryEmptyState from "@/components/EmptyState/RetryEmptyState";
import {
  getAgent,
  listAgents,
  listMCPServerInstances,
  listPolicies,
  previewEffectivePolicy,
} from "@/lib/api";
import { apiErrorMessage } from "@/lib/api-errors";
import type { Policy } from "@/types/policies";
import PoliciesEditableView from "../../../policies/components/PoliciesEditableView";

const failed = (label: string) => (error: unknown) => {
  console.error(label, error);
  return { data: undefined, error, status: undefined };
};

/**
 * The policies an agent runs under: the ones merged into its effective policy
 * (workspace, project, its own) and any aimed at it that are switched off.
 */
export async function AgentPoliciesData({ agentRef }: { agentRef: string }) {
  const agentRes = await getAgent(agentRef);
  const agent = agentRes.data;
  if (!agent) notFound();
  const t = await getTranslations("AgentsPage");

  const [effectiveRes, policiesRes, agentsRes, connectionsRes] =
    await Promise.all([
      previewEffectivePolicy({ agent_id: agent.id }).catch(
        failed("Failed to load the agent's effective policy")
      ),
      listPolicies().catch(failed("Failed to load policies")),
      listAgents().catch(failed("Failed to load agents for policy names")),
      listMCPServerInstances().catch(
        failed("Failed to load connections for policy names")
      ),
    ]);

  const loadError = [policiesRes, effectiveRes].find((res) => res.error);
  if (loadError) {
    console.error("Failed to load the agent's policies", loadError.error);
    return (
      <RetryEmptyState
        title={t("policiesLoadFailed")}
        description={apiErrorMessage(loadError, t("policiesLoadFailed"))}
        iconsType="audit"
      />
    );
  }

  const sourceIds = new Set(
    effectiveRes.data?.effective_policy?.source_policy_ids ?? []
  );
  const policies = ((policiesRes.data as Policy[] | null) ?? []).filter(
    (policy) =>
      (policy.id && sourceIds.has(policy.id)) ||
      (policy.subject_type === "agent" && policy.subject_id === agent.id)
  );

  if (agentsRes.error) {
    console.error("Failed to load agents for policy names", agentsRes.error);
  }
  if (connectionsRes.error) {
    console.error(
      "Failed to load connections for policy names",
      connectionsRes.error
    );
  }

  return (
    <PoliciesEditableView
      policies={policies}
      agents={(agentsRes.data ?? []).map((a) => ({ id: a.id, name: a.name }))}
      connectionNames={
        new Map((connectionsRes.data ?? []).map((c) => [c.id, c.name]))
      }
      emptyTitle={t("policiesEmptyTitle")}
      emptyDescription={t("policiesEmptyDescription")}
      newPolicyHref={`/policies/new?agent=${agent.id}`}
    />
  );
}
