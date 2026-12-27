import { getTranslations } from "next-intl/server";
import { BoardColumns } from "@/components/board";
import RetryEmptyState from "@/components/EmptyState/RetryEmptyState";
import { WorkspaceScope } from "@/hooks/useWorkspaceNavigation";
import { getDashboard, getPricingCurrency } from "@/lib/api-dashboard";
import { apiErrorMessage } from "@/lib/api-errors";
import { AgentsPanel } from "./AgentsPanel";
import { AttentionPanel } from "./AttentionPanel";
import { NextRuns } from "./NextRuns";
import { SpendCard } from "./SpendCard";
import { WalletAlerts } from "./WalletAlerts";

/**
 * One workspace at a glance: what needs the viewer, what its agents did, what
 * starts next and what the month cost. `workspace` names it when the page is not inside
 * it (the all-workspaces page); its links then lead into that workspace.
 */
export async function DashboardData({
  workspace,
}: { workspace?: string } = {}) {
  const [result, pricing] = await Promise.all([
    getDashboard(workspace).catch((e: unknown) => {
      console.error("Failed to load dashboard", e);
      return { data: undefined, error: e, status: undefined };
    }),
    getPricingCurrency(),
  ]);
  const currency = pricing.ok ? pricing.currency : null;
  const data = result.data;

  if (result.error || !data) {
    const t = await getTranslations("DashboardPage");
    return (
      <div className="p-6">
        <RetryEmptyState
          title={t("couldntLoadTitle")}
          description={apiErrorMessage(result, t("couldntLoadTitle"))}
        />
      </div>
    );
  }

  const board = (
    <BoardColumns
      left={[
        <AttentionPanel
          key="attention"
          blockers={data.blockers}
          health={data.health}
        />,
        <AgentsPanel
          key="agents"
          active={data.active_tasks}
          recent={data.recent_tasks}
          blockers={data.blockers}
        />,
      ]}
      right={[
        <div key="money">
          <WalletAlerts
            wallets={data.blockers.wallet_exhausted}
            currency={currency}
          />
          <div className="flex flex-col px-10 pb-8 pt-7">
            <SpendCard
              spend={data.spend}
              trend={data.daily_spend}
              topAgents={data.top_agents}
              currency={currency}
              compact
            />
          </div>
        </div>,
        <NextRuns key="schedule" schedule={data.schedule} />,
      ]}
    />
  );
  return workspace ? (
    <WorkspaceScope slug={workspace}>{board}</WorkspaceScope>
  ) : (
    board
  );
}
