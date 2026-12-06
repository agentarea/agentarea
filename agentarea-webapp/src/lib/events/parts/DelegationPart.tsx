"use client";

import React from "react";
import { useLocale, useTranslations } from "next-intl";
import { ArrowUpRight } from "lucide-react";
import { AgentAvatar } from "@/components/AgentAvatar";
import { TaskStatus } from "@/components/TaskStatus";
import WorkspaceLink from "@/components/WorkspaceLink";
import { useCurrency } from "@/hooks/useCurrency";
import { formatMoney } from "@/lib/money";
import type { Part } from "../contract";
import { delegationOf } from "../delegation";

/** A subtask handed to another agent: who got it, how it ended, what it cost. */
export const DelegationPart: React.FC<{ part: Part }> = ({ part }) => {
  const t = useTranslations("Chat.delegation");
  const locale = useLocale();
  const { currency } = useCurrency();
  const d = delegationOf(part);
  if (!d) return null;

  const money = (amount: number) => formatMoney(amount, currency, locale);
  const cost =
    d.spent != null && d.reserved != null
      ? t("spentOfReserved", {
          spent: money(d.spent),
          reserved: money(d.reserved),
        })
      : d.spent != null
        ? t("spent", { spent: money(d.spent) })
        : d.reserved != null
          ? t("reserved", { reserved: money(d.reserved) })
          : null;
  const failed = d.status === "failed" || d.status === "cancelled";

  return (
    <div className="rounded-md border border-border bg-muted/30 px-3 py-2 text-[13px] leading-5">
      <div className="flex min-w-0 items-center gap-2">
        <AgentAvatar
          agent={{ id: d.agentId ?? d.agentName, name: d.agentName }}
          size="xs"
        />
        <span className="min-w-0 truncate text-foreground">
          {t("title", { agent: d.agentName })}
        </span>
        <TaskStatus status={d.status} size="sm" />
        {d.childTaskId && !d.remote && (
          <WorkspaceLink
            href={`/tasks/${d.childTaskId}`}
            className="ml-auto inline-flex shrink-0 items-center gap-0.5 text-muted-foreground hover:text-foreground"
          >
            {t("open")}
            <ArrowUpRight aria-hidden className="h-3.5 w-3.5" />
          </WorkspaceLink>
        )}
      </div>
      {d.message && (
        <p className="mt-1 line-clamp-2 whitespace-pre-line text-muted-foreground">
          {d.message}
        </p>
      )}
      {(cost || (failed && d.error)) && (
        <p className="mt-1 text-xs text-muted-foreground">
          {[cost, failed ? d.error : null].filter(Boolean).join(" · ")}
        </p>
      )}
    </div>
  );
};

export default DelegationPart;
