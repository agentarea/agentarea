"use client";

import { useMemo } from "react";
import { useTranslations } from "next-intl";
import EmptyState from "@/components/EmptyState";
import PoliciesScene from "@/components/illustrations/PoliciesScene";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";
import type { Policy } from "@/types/policies";
import PoliciesList from "./PoliciesList";
import type { ConnectionNames } from "./policy-rules";

interface AgentOption {
  id: string;
  name: string;
  icon?: string | null;
}

interface PoliciesEditableViewProps {
  policies: Policy[];
  agents: AgentOption[];
  connectionNames: ConnectionNames;
  /** Replaces the workspace's empty state, e.g. on an agent's tab. */
  emptyTitle?: string;
  emptyDescription?: string;
  newPolicyHref?: string;
}

export default function PoliciesEditableView({
  policies,
  agents,
  connectionNames,
  emptyTitle,
  emptyDescription,
  newPolicyHref = "/policies/new",
}: PoliciesEditableViewProps) {
  const router = useWorkspaceRouter();
  const t = useTranslations("PoliciesPage");

  const policyById = useMemo(
    () => new Map(policies.map((p) => [p.id, p])),
    [policies]
  );

  const handleEditRule = (ruleId: string) => {
    const policy = policyById.get(ruleId);
    if (!policy) return;
    router.push(`/policies/${policy.id}`);
  };

  return (
    <>
      {policies.length === 0 ? (
        <EmptyState
          title={emptyTitle ?? t("empty.title")}
          description={emptyDescription ?? t("empty.description")}
          visual={<PoliciesScene />}
          hints={[
            { text: t("empty.hints.allow") },
            { text: t("empty.hints.cap") },
            { text: t("empty.hints.approval"), href: "/inbox" },
          ]}
          action={{ label: t("newPolicy"), href: newPolicyHref }}
        />
      ) : (
        <PoliciesList
          policies={policies}
          agents={agents}
          connectionNames={connectionNames}
          onEditRule={handleEditRule}
        />
      )}
    </>
  );
}
