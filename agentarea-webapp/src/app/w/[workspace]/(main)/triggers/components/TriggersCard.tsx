import { useTranslations } from "next-intl";
import { Zap } from "lucide-react";
import type { TriggerResponse } from "@/api/client";
import {
  EmptyRow,
  GlanceRow,
  SectionCard,
  SectionCardHead,
} from "@/components/Overview/OverviewCard";
import SectionLoadError from "@/components/SectionLoadError";
import {
  describeTriggerSchedule,
  getTriggerHealth,
  TriggerSourceMark,
} from "./triggerDisplay";

const SHOWN_TRIGGERS = 8;

/**
 * The schedules and events that start an agent's work, on first: a card of an
 * overview. Every trigger shows, switched off too; the first few are listed.
 */
export function TriggersCard({
  section,
  names,
}: {
  section: { items: TriggerResponse[] } | { error: string };
  /** Agent names by id: set where the card lists several agents' triggers. */
  names?: Map<string, string>;
}) {
  const t = useTranslations("TriggersCard");
  const items =
    "items" in section
      ? [...section.items].sort(
          (a, b) =>
            Number(b.is_active) - Number(a.is_active) ||
            a.name.localeCompare(b.name)
        )
      : [];
  return (
    <SectionCard>
      <SectionCardHead
        icon={<Zap />}
        title={t("title")}
        count={items.length || undefined}
        link={{ label: t("all"), href: "/triggers" }}
      />
      {"error" in section ? (
        <SectionLoadError message={section.error} />
      ) : items.length ? (
        items.slice(0, SHOWN_TRIGGERS).map((trigger) => {
          const on = getTriggerHealth(trigger) === "active";
          const when =
            trigger.trigger_type === "cron"
              ? describeTriggerSchedule(trigger)
              : t("event");
          return (
            <GlanceRow
              key={trigger.id}
              href={`/triggers/${trigger.id}`}
              tile={<TriggerSourceMark trigger={trigger} size={28} />}
              title={trigger.name}
              sub={[when, names?.get(trigger.agent_id)]
                .filter(Boolean)
                .join(" · ")}
              trailing={
                <span className={on ? "text-foreground/80" : undefined}>
                  {on ? t("on") : t("off")}
                </span>
              }
            />
          );
        })
      ) : (
        <EmptyRow text={t("empty")} />
      )}
    </SectionCard>
  );
}
