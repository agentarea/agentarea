"use client";

import { useState } from "react";
import { useLocale } from "next-intl";
import FormError from "@/components/FormError";
import { InfoPanelBody, InfoPanelShell } from "@/components/InfoPanel";
import { useCurrency } from "@/hooks/useCurrency";
import type { EffectivePolicy } from "@/types/policies";
import ActivitySummary, {
  TaskActivitySummary,
} from "./components/ActivitySummary";
import BudgetInfo from "./components/BudgetInfo";
import Details from "./components/Details";
import Documents from "./components/Documents";
import Files from "./components/Files";
import KeyMetrics from "./components/KeyMetrics";
import Metadata from "./components/Metadata";
import ModelInfo from "./components/ModelInfo";
import Participants from "./components/Participants";
import PolicyInfo from "./components/PolicyInfo";
import TaskInfoHeader from "./components/TaskInfoHeader";
import TaskInfoTabs from "./components/TaskInfoTabs";
import type { CostBreakdown } from "./costBreakdown";
import { Task } from "./types";

interface TaskInfoPanelProps {
  task?: Task | null;
  agentId?: string; // Optional agentId if no task
  currentStatus?: string;
  executionStatus?: string;
  isActive?: boolean;
  startTime?: string;
  endTime?: string;
  executionTime?: string;
  activitySummary?: TaskActivitySummary;
  artifacts?: unknown[];
  totalCost?: number | null;
  costBreakdown?: CostBreakdown | null;
  budgetLimit?: number | null;
  policy?: EffectivePolicy | null;
  policyError?: string | null;
  statusError?: string | null;
}

export default function TaskInfoPanel({
  task,
  agentId,
  currentStatus = "unknown",
  executionStatus,
  isActive = false,
  startTime = "",
  endTime,
  executionTime = "N/A",
  activitySummary,
  artifacts,
  totalCost,
  costBreakdown,
  budgetLimit,
  policy,
  policyError,
  statusError,
}: TaskInfoPanelProps) {
  const [activeTab, setActiveTab] = useState<"overview" | "model">("overview");
  const locale = useLocale();
  const { currency } = useCurrency();

  const formattedStart = startTime
    ? new Date(startTime).toLocaleString(locale)
    : "N/A";
  const formattedEnd = endTime ? new Date(endTime).toLocaleString(locale) : "—";

  // If we have no task but have an agentId, we show ModelInfo directly (Agent Info mode)
  if (!task && agentId) {
    return (
      <InfoPanelShell>
        <InfoPanelBody className="space-y-3">
          <ModelInfo agentId={agentId} />
        </InfoPanelBody>
      </InfoPanelShell>
    );
  }

  if (!task) {
    return null;
  }

  return (
    <InfoPanelShell>
      <TaskInfoHeader task={task} currentStatus={currentStatus} />
      <TaskInfoTabs activeTab={activeTab} setActiveTab={setActiveTab} />
      <InfoPanelBody className="space-y-1.5">
        {activeTab === "overview" && (
          <>
            {statusError && <FormError>{statusError}</FormError>}
            <KeyMetrics
              currentStatus={currentStatus}
              executionStatus={executionStatus}
              isActive={isActive}
              executionTime={executionTime}
              formattedStart={formattedStart}
              formattedEnd={formattedEnd}
            />

            <Documents artifacts={artifacts} />

            {(totalCost != null || budgetLimit != null || costBreakdown) && (
              <BudgetInfo
                totalCost={totalCost ?? 0}
                budgetLimit={budgetLimit ?? null}
                subtasks={activitySummary?.subtasks}
                breakdown={costBreakdown}
                agentId={task.agent_id}
                agentName={task.agent_name}
                currency={costBreakdown?.currency ?? currency}
                locale={locale}
              />
            )}

            <Participants
              agentId={task.agent_id}
              agentName={task.agent_name}
              delegatedAgents={activitySummary?.delegatedAgents}
              subtasks={activitySummary?.subtasks}
              provenance={task.provenance}
              requester={task.requester}
            />
            <Files files={activitySummary?.files} />
            <ActivitySummary
              summary={activitySummary}
              currency={currency}
              locale={locale}
            />
            <Details>
              <PolicyInfo
                policy={policy}
                error={policyError}
                currency={currency}
                locale={locale}
              />
              <Metadata task={task} />
            </Details>
          </>
        )}

        {activeTab === "model" && <ModelInfo task={task} isActive={isActive} />}
      </InfoPanelBody>
    </InfoPanelShell>
  );
}
