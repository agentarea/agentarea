import { getTranslations } from "next-intl/server";
import { BoardColumns } from "@/components/board";
import RetryEmptyState from "@/components/EmptyState/RetryEmptyState";
import { WorkspaceScope } from "@/hooks/useWorkspaceNavigation";
import {
  getDashboard,
  getPricingCurrency,
  getStreams,
} from "@/lib/api-dashboard";
import { apiErrorMessage } from "@/lib/api-errors";
import { ActivityPanel } from "./ActivityPanel";
import { AttentionPanel } from "./AttentionPanel";
import { ScheduleCalendar } from "./ScheduleCalendar";
import { SpendCard } from "./SpendCard";
import { StreamsPanel } from "./StreamsPanel";
import { WalletAlerts } from "./WalletAlerts";

/**
 * One workspace at a glance. `workspace` names it when the page is not inside
 * it (the all-workspaces page); its links then lead into that workspace.
 */
export async function DashboardData({
  workspace,
}: { workspace?: string } = {}) {
  const [result, pricing, streamsResult] = await Promise.all([
    getDashboard(workspace).catch((e: unknown) => {
      console.error("Failed to load dashboard", e);
      return { data: undefined, error: e, status: undefined };
    }),
    getPricingCurrency(),
    getStreams(workspace).catch((e: unknown) => ({
      data: undefined,
      error: e,
      status: undefined,
    })),
  ]);
  if (streamsResult.error || !streamsResult.data) {
    console.error(
      "Failed to load the streams of the dashboard",
      streamsResult.error
    );
  }
  const streams = streamsResult.data ?? null;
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
        <ScheduleCalendar key="schedule" schedule={data.schedule} />,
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
        <StreamsPanel key="streams" streams={streams} />,
        <ActivityPanel
          key="activity"
          active={data.active_tasks}
          recent={data.recent_tasks}
          currency={currency}
        />,
      ]}
    />
  );
  return workspace ? (
    <WorkspaceScope slug={workspace}>{board}</WorkspaceScope>
  ) : (
    board
  );
}
