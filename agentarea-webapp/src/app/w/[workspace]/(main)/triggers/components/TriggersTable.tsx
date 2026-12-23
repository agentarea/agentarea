"use client";

import { useFormatter, useNow, useTranslations } from "next-intl";
import { AgentAvatar } from "@/components/AgentAvatar";
import SourceMark from "@/components/SourceMark";
import Table, { type Column } from "@/components/Table/Table";
import { StatusIndicator } from "@/components/ui/status-indicator";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";
import { getTriggerStatusPresentation } from "@/lib/status";
import { parseUtcTimestamp } from "@/utils/dateUtils";
import {
  describeTriggerSchedule,
  describeTriggerSources,
  getTriggerDisplayName,
  getTriggerHealth,
  TriggerSourceMark,
  type EnrichedTrigger,
} from "./triggerDisplay";
import TriggerSwitch from "./TriggerSwitch";

interface TriggersTableProps {
  triggers: EnrichedTrigger[];
  /** Grouped view already names the channel in the section header. */
  hideChannelColumn?: boolean;
  /** One agent's own list already says whose they are. */
  hideAgentColumn?: boolean;
}

export default function TriggersTable({
  triggers,
  hideChannelColumn = false,
  hideAgentColumn = false,
}: TriggersTableProps) {
  const t = useTranslations("TriggersPage.table");
  const tStatus = useTranslations("TriggersPage.status");
  const tCommon = useTranslations("TriggersPage");
  const router = useWorkspaceRouter();
  const format = useFormatter();
  const now = useNow({ updateInterval: 60_000 });
  const relative = (value: string) => {
    const date = parseUtcTimestamp(value);
    return date ? format.relativeTime(date, { now, style: "narrow" }) : "—";
  };

  const columns: Column<EnrichedTrigger>[] = [
    // Leads the row: the icon belongs to what fires the trigger, which is what
    // this column spells out, not to the trigger's own name.
    {
      header: t("when"),
      accessor: "when",
      headerClassName: "w-[200px]",
      render: (_value, trigger) => {
        if (!trigger) return null;
        const sources = describeTriggerSources(trigger);
        return (
          <span className="flex min-w-0 items-center gap-2.5">
            {trigger.sources?.[0] ? (
              <SourceMark
                identity={trigger.sources[0].identity}
                hueKey={trigger.sources[0].name}
                size={28}
              />
            ) : (
              <TriggerSourceMark trigger={trigger} size={28} />
            )}
            <span
              className="truncate text-compact text-muted-foreground"
              title={trigger.sources?.map((s) => s.name).join("\n")}
            >
              {trigger.trigger_type !== "stream"
                ? describeTriggerSchedule(trigger)
                : trigger.platform_stream
                  ? tCommon("onAgentTasks")
                  : sources
                    ? tCommon("onSourceEvents", { source: sources })
                    : tCommon("onStreamEvents")}
            </span>
          </span>
        );
      },
    },
    {
      header: t("name"),
      accessor: "name",
      headerClassName: "w-[320px]",
      render: (_value, trigger) =>
        trigger ? (
          <span className="block truncate text-control font-medium text-foreground group-hover:text-link">
            {trigger.name}
          </span>
        ) : null,
    },
    ...(hideChannelColumn
      ? []
      : [
          {
            header: t("channel"),
            accessor: "channel",
            headerClassName: "hidden w-[150px] sm:table-cell",
            cellClassName: "hidden sm:table-cell",
            render: (_value, trigger) => {
              if (!trigger) return null;
              const sources = describeTriggerSources(trigger);
              return (
                <span className="block truncate text-compact text-muted-foreground">
                  {sources
                    ? [sources, trigger.stream_name].filter(Boolean).join(" · ")
                    : getTriggerDisplayName(trigger, (type) =>
                        tCommon(`type.${type}`)
                      )}
                </span>
              );
            },
          } satisfies Column<EnrichedTrigger>,
        ]),
    ...(hideAgentColumn
      ? []
      : [
          {
            header: t("agent"),
            accessor: "agent_name",
            headerClassName: "hidden w-[170px] md:table-cell",
            cellClassName: "hidden md:table-cell",
            render: (_value, trigger) =>
              trigger ? (
                <span className="flex min-w-0 items-center gap-2">
                  {trigger.agent_name && (
                    <AgentAvatar
                      agent={{
                        id: trigger.agent_id || trigger.agent_name,
                        name: trigger.agent_name,
                      }}
                      size="xs"
                    />
                  )}
                  <span className="truncate text-compact text-muted-foreground">
                    {trigger.agent_name || "—"}
                  </span>
                </span>
              ) : null,
          } satisfies Column<EnrichedTrigger>,
        ]),
    {
      header: t("lastRun"),
      accessor: "last_run",
      headerClassName: "hidden w-[130px] lg:table-cell",
      cellClassName: "hidden lg:table-cell",
      render: (_value, trigger) => {
        if (!trigger?.last_execution_at) {
          return <span className="text-compact text-muted-foreground">—</span>;
        }
        const failing = Number(trigger.consecutive_failures ?? 0) > 0;
        return (
          <span className="flex items-center gap-1 text-compact text-muted-foreground">
            <StatusIndicator
              kind={failing ? "failed" : "done"}
              size="sm"
              aria-label={t("lastRun")}
              title={t("lastRun")}
            />
            {relative(trigger.last_execution_at)}
          </span>
        );
      },
    },
    {
      header: t("created"),
      accessor: "created",
      headerClassName: "hidden w-[120px] xl:table-cell",
      cellClassName: "hidden xl:table-cell",
      render: (_value, trigger) =>
        trigger?.created_at ? (
          <span className="text-compact text-muted-foreground">
            {relative(trigger.created_at)}
          </span>
        ) : (
          <span className="text-compact text-muted-foreground">—</span>
        ),
    },
    {
      header: t("status"),
      accessor: "status",
      headerClassName: "w-[170px]",
      // On or off is the switch; words only for what the switch cannot say.
      render: (_value, trigger) => {
        if (!trigger) return null;
        const health = getTriggerHealth(trigger);
        const status = getTriggerStatusPresentation(health);
        return (
          <span className="flex min-w-0 items-center gap-2">
            <TriggerSwitch
              key={`${trigger.id}-${trigger.is_active}`}
              triggerId={trigger.id}
              name={trigger.name}
              active={Boolean(trigger.is_active)}
              disabled={health === "needs_owner"}
            />
            {(health === "error" || health === "needs_owner") && (
              <StatusIndicator
                size="sm"
                kind={status.kind}
                className="min-w-0 truncate"
              >
                {tStatus(health)}
              </StatusIndicator>
            )}
          </span>
        );
      },
    },
  ];

  return (
    // Fixed layout, not auto: the grouped view renders one table per channel,
    // and content-derived widths would make each group's columns land in a
    // different place.
    <Table
      className="table-fixed"
      data={triggers}
      columns={columns}
      onRowClick={(trigger) => router.push(`/triggers/${trigger.id}`)}
    />
  );
}
