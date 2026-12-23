"use client";

import { useTranslations } from "next-intl";
import Image from "next/image";
import { CalendarClock, Play, Radio, Zap, type LucideIcon } from "lucide-react";
import { TaskCreator } from "@/components/TaskCreator";
import { Badge } from "@/components/ui/badge";
import { EntityAvatar } from "@/components/ui/entity-avatar";
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import Link from "@/components/WorkspaceLink";
import { ENTITY_ICONS } from "@/lib/entity-icons";
import { sourceTypeBySlug, type SourceType } from "@/lib/sourceTypes";
import {
  getTaskChannel,
  getTaskSource,
  type TaskSourceKind,
} from "@/lib/taskSource";
import { cn } from "@/lib/utils";

const AgentIcon = ENTITY_ICONS.agent;

const KIND_ICONS: Partial<Record<TaskSourceKind, LucideIcon>> = {
  schedule: CalendarClock,
  event: Radio,
  trigger: Zap,
  manual_run: Play,
  delegation: AgentIcon,
};

/** Channels with a word of their own; any other is shown as recorded. */
const CHANNEL_LABEL_KEYS: Record<string, string> = {
  web: "web",
  desktop: "desktop",
  api: "api",
  a2a: "a2a",
};

/** Kinds whose label is a word to translate; the rest are product names. */
const KIND_LABEL_KEYS: Partial<Record<TaskSourceKind, string>> = {
  manual_run: "manualRun",
  delegation: "delegation",
  schedule: "schedule",
  event: "event",
  trigger: "trigger",
};

interface TaskSourceBadgeProps {
  parameters?: Record<string, unknown> | null;
  /** tasks.created_by — the principal the task belongs to. */
  createdBy?: string | null;
  /** provenance.origin_type — names the channel when the parameters do not. */
  originType?: string | null;
  /**
   * Principal id -> display name, resolved by the caller via GET /v1/principals.
   * Covers both the task's own creator and any principal the source names (the
   * delegating agent). An id missing from the map is one nothing could resolve.
   */
  principalNames?: Record<string, string>;
  /** Names and draws the event's provider. Which providers exist is its business, not ours. */
  sourceTypes?: SourceType[];
  size?: "default" | "sm";
  className?: string;
}

export function TaskSourceBadge({
  parameters,
  createdBy,
  originType,
  principalNames = {},
  sourceTypes = [],
  size = "sm",
  className,
}: TaskSourceBadgeProps) {
  const t = useTranslations("TasksPage");
  const source = getTaskSource(parameters ?? undefined);
  const createdByName = createdBy ? principalNames[createdBy] : undefined;

  // "Manual" only ever meant "nothing automated matched", which is a fact about
  // the absence of a trigger rather than about the task. The person who started
  // it is the useful answer, so they take the chip's place outright.
  if (source.kind === "manual") {
    const channel = getTaskChannel(parameters, originType);
    const channelKey = channel ? CHANNEL_LABEL_KEYS[channel] : undefined;
    const via = channelKey ? t(`channel.${channelKey}`) : channel;
    return <TaskCreator userId={createdBy} name={createdByName} via={via} />;
  }

  // A delegated task's chip names the agent it came from and leads to the
  // task that agent was running; a person keeps the avatar, a source the chip.
  const delegator = source.principalId
    ? principalNames[source.principalId]
    : undefined;
  if (source.kind === "delegation" && delegator && source.parentTaskId) {
    return (
      <Link
        href={`/tasks/${source.parentTaskId}`}
        title={t("delegatedBy", { agent: delegator })}
        className="inline-flex min-w-0 max-w-full rounded-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
      >
        <Badge
          variant="zinc"
          size={size}
          className={cn("min-w-0 hover:bg-muted", className)}
        >
          <AgentIcon aria-hidden className="h-3 w-3 shrink-0" />
          <span className="truncate">{delegator}</span>
        </Badge>
      </Link>
    );
  }

  // A source may name a principal of its own — the agent that delegated. It
  // stays a name we looked up, never the id: an unresolved one simply goes
  // unmentioned.
  const detail =
    source.detail ??
    (source.principalId ? principalNames[source.principalId] : undefined);

  const entry = sourceTypeBySlug(sourceTypes, source.sourceType);
  // One tone for every source. A per-source palette cannot survive an open set
  // — there is no colour to hand a channel that did not exist when this shipped
  // — and it never encoded anything anyway. A slug the catalog no longer has
  // is still shown as the slug rather than as an anonymous "Event".
  const kindKey = KIND_LABEL_KEYS[source.kind];
  const label =
    entry?.name ??
    source.sourceType ??
    (kindKey ? t(`sourceKind.${kindKey}`) : source.label);

  // Laid out as a person is in the same column, a mark and a name, so a
  // schedule reads as one more author rather than as a grey label.
  const KindIcon = KIND_ICONS[source.kind] ?? Zap;
  const badge = (
    <span className={cn("inline-flex min-w-0 items-center gap-2", className)}>
      <EntityAvatar
        size={20}
        variant="soft"
        icon={
          entry?.icon_url ? (
            <Image
              src={entry.icon_url}
              alt=""
              aria-hidden
              width={12}
              height={12}
            />
          ) : (
            <KindIcon strokeWidth={1.85} />
          )
        }
        aria-hidden
      />
      {/* The name answers "where from". The specific instance — a trigger's
          name, a chat title — is a different question, and trigger names are
          sentences of their own ("PR opened → SEO review"), so they live in
          the tooltip. */}
      <span className="max-w-[140px] truncate text-caption text-foreground">
        {label}
      </span>
    </span>
  );

  if (!detail && !createdByName) {
    return badge;
  }

  return (
    <TooltipProvider delayDuration={150}>
      <Tooltip>
        <TooltipTrigger asChild>
          <span className="inline-flex">{badge}</span>
        </TooltipTrigger>
        <TooltipContent>
          <div>
            <span className="font-medium">{label}</span>
            {detail && <span className="opacity-70"> · {detail}</span>}
          </div>
          {/* An automated task still has an owner — the person whose trigger or
              channel it is. There is no column left to put them in, so the
              tooltip carries them rather than dropping the fact. */}
          {createdByName && (
            <div className="opacity-70">
              {t("startedBy")}: {createdByName}
            </div>
          )}
        </TooltipContent>
      </Tooltip>
    </TooltipProvider>
  );
}
