import type { ReactNode } from "react";
import { useLocale, useTranslations } from "next-intl";
import { DollarSign } from "lucide-react";
import type { TaskCostTool } from "@/api/client/types.gen";
import { AgentAvatar } from "@/components/AgentAvatar";
import { InfoPanelRow } from "@/components/InfoPanel";
import { TaskStatus } from "@/components/TaskStatus";
import { EntityAvatar } from "@/components/ui/entity-avatar";
import { ENTITY_ICONS } from "@/lib/entity-icons";
import type { Delegation } from "@/lib/events/delegation";
import { formatMoney } from "@/lib/money";
import {
  spentOnTools,
  type AgentCost,
  type CostBreakdown,
  type ModelUsage,
  type SubtaskCost,
} from "../costBreakdown";
import Section from "./Section";

const AVATAR_SIZE = 20;
const ToolIcon = ENTITY_ICONS.tool;

interface BudgetInfoProps {
  totalCost: number;
  budgetLimit: number | null;
  /** Subtasks handed to other agents: what they spent is part of the cost. */
  subtasks?: Delegation[];
  /** What the cost went on, from the ledger; without it only the total shows. */
  breakdown?: CostBreakdown | null;
  agentId?: string;
  agentName?: string | null;
  currency?: string | null;
  locale?: string;
}

type Money = (amount: number) => string;

function Amount({ children }: { children: ReactNode }) {
  return (
    <span className="shrink-0 text-[12px] tabular-nums text-foreground">
      {children}
    </span>
  );
}

function useUsageLine(usage: ModelUsage): string | null {
  const t = useTranslations("TaskInfoPanel");
  const locale = useLocale();
  if (usage.calls === 0) return null;
  const parts = [
    usage.models.join(", "),
    t("costCalls", { count: usage.calls }),
  ];
  if (usage.tokens > 0) {
    parts.push(
      t("costTokens", {
        tokens: new Intl.NumberFormat(locale, {
          notation: "compact",
        }).format(usage.tokens),
      })
    );
  }
  return parts.join(" · ");
}

function ToolRows({ tools, money }: { tools: TaskCostTool[]; money: Money }) {
  const t = useTranslations("TaskInfoPanel");
  const shown = spentOnTools(tools);
  if (shown.length === 0) return null;
  return (
    <div className="ml-6 space-y-0.5">
      {shown.map((tool) => {
        const facts = [t("costCalls", { count: tool.calls })];
        if (tool.failed > 0) {
          facts.push(t("costFailed", { count: tool.failed }));
        }
        if (tool.server) facts.push(tool.server);
        return (
          <InfoPanelRow
            key={`${tool.server ?? ""}:${tool.name}`}
            avatar={
              <EntityAvatar
                size={AVATAR_SIZE}
                variant="soft"
                icon={<ToolIcon strokeWidth={1.85} />}
                aria-hidden
              />
            }
            name={tool.name}
            sub={facts.join(" · ")}
            href={
              tool.connection_id
                ? `/connections/${tool.connection_id}`
                : undefined
            }
            newTab
            trailing={
              <Amount>
                {tool.amount > 0 ? (
                  money(tool.amount)
                ) : (
                  <span className="text-muted-foreground">{t("costFree")}</span>
                )}
              </Amount>
            }
          />
        );
      })}
    </div>
  );
}

function AgentCostRow({
  agentId,
  name,
  badge,
  sub,
  href,
  cost,
  amount,
  money,
}: {
  agentId: string;
  name: string;
  badge?: ReactNode;
  sub: string | null;
  href: string;
  cost: AgentCost;
  amount: number;
  money: Money;
}) {
  return (
    <InfoPanelRow
      avatar={<AgentAvatar agent={{ id: agentId, name }} size="xs" />}
      name={name}
      badge={badge}
      sub={sub}
      href={href}
      newTab
      trailing={<Amount>{money(amount)}</Amount>}
    >
      <ToolRows tools={cost.tools} money={money} />
    </InfoPanelRow>
  );
}

function SubtaskCostRow({
  subtask,
  money,
}: {
  subtask: SubtaskCost;
  money: Money;
}) {
  const t = useTranslations("TaskInfoPanel");
  const usage = useUsageLine(subtask.usage);
  return (
    <AgentCostRow
      agentId={subtask.agentId}
      name={subtask.agentName ?? t("roleSubtask")}
      badge={<TaskStatus status={subtask.status} caption="never" />}
      sub={usage}
      href={`/tasks/${subtask.taskId}`}
      cost={subtask}
      amount={subtask.total}
      money={money}
    />
  );
}

function PaidBy({
  breakdown,
  money,
}: {
  breakdown: CostBreakdown;
  money: Money;
}) {
  const t = useTranslations("TaskInfoPanel");
  if (breakdown.ownKeys <= 0) return null;
  const rows: [string, number][] = [
    [t("costFromBalance"), breakdown.charged],
    [t("costOnOwnKeys"), breakdown.ownKeys],
  ];
  return (
    <dl className="space-y-0.5 text-[11px]">
      {rows.map(([label, amount]) => (
        <div key={label} className="flex items-center justify-between">
          <dt className="text-muted-foreground">{label}</dt>
          <dd className="tabular-nums text-foreground">{money(amount)}</dd>
        </div>
      ))}
    </dl>
  );
}

export default function BudgetInfo({
  totalCost,
  budgetLimit,
  subtasks = [],
  breakdown = null,
  agentId,
  agentName,
  currency = null,
  locale = "en",
}: BudgetInfoProps) {
  const t = useTranslations("TaskInfoPanel");

  const money = (amount: number) => formatMoney(amount, currency, locale);
  const total = breakdown?.total ?? totalCost;
  const ownUsage = useUsageLine(
    breakdown?.own.usage ?? { models: [], calls: 0, tokens: 0, amount: 0 }
  );
  const subtaskSpent = subtasks.reduce((sum, s) => sum + (s.spent ?? 0), 0);
  const subtaskReserved = subtasks
    .filter((s) => s.status === "running")
    .reduce((sum, s) => sum + (s.reserved ?? 0), 0);
  const costPct =
    budgetLimit && budgetLimit > 0
      ? Math.min((total / budgetLimit) * 100, 100)
      : null;
  const ownSpent =
    breakdown &&
    (breakdown.own.usage.calls > 0 || breakdown.own.tools.length > 0);

  return (
    <Section title={t("budget")} contentClassName="text-xs space-y-1.5">
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-1.5 text-[11px] font-medium uppercase tracking-wide text-muted-foreground">
          <DollarSign className="h-3 w-3 text-primary" />
          {t("cost")}
        </div>
        <span className="text-sm font-semibold text-foreground">
          {money(total)}
          {budgetLimit != null && (
            <span className="font-normal text-muted-foreground">
              {" "}
              / {money(budgetLimit)}
            </span>
          )}
        </span>
      </div>
      {costPct != null && (
        <div className="h-1.5 w-full overflow-hidden rounded-full bg-muted">
          <div
            className={`h-full rounded-full transition-[width] ${
              costPct > 90
                ? "bg-destructive"
                : costPct > 70
                  ? "bg-primary"
                  : "bg-primary"
            }`}
            style={{ width: `${costPct}%` }}
          />
        </div>
      )}
      {breakdown && <PaidBy breakdown={breakdown} money={money} />}
      {!breakdown && subtaskSpent > 0 && (
        <div className="text-[11px] text-muted-foreground">
          {t("costSplit", {
            own: money(Math.max(totalCost - subtaskSpent, 0)),
            subtasks: money(subtaskSpent),
          })}
        </div>
      )}
      {subtaskReserved > 0 && (
        <div className="text-[11px] text-muted-foreground">
          {t("subtasksReserved", { reserved: money(subtaskReserved) })}
        </div>
      )}
      {breakdown && (ownSpent || breakdown.subtasks.length > 0) && (
        <div className="space-y-0.5 pt-1">
          <div className="text-[11px] font-medium uppercase tracking-wide text-muted-foreground">
            {t("costSpentOn")}
          </div>
          {ownSpent && agentId && (
            <AgentCostRow
              agentId={agentId}
              name={agentName || t("agent")}
              sub={ownUsage}
              href={`/agents/${agentId}`}
              cost={breakdown.own}
              amount={breakdown.own.total}
              money={money}
            />
          )}
          {breakdown.subtasks.map((s) => (
            <SubtaskCostRow key={s.taskId} subtask={s} money={money} />
          ))}
        </div>
      )}
    </Section>
  );
}
