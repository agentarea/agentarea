import { useTranslations } from "next-intl";
import type { AgentVersionSummary } from "@/api/client/types.gen";
import EventTime from "@/components/EventTime";
import { Badge } from "@/components/ui/badge";
import Link from "@/components/WorkspaceLink";
import { cn } from "@/lib/utils";

/** The versions, newest first: what each changed, by whom and when. */
export default function VersionList({
  versions,
  selected,
  path,
  creators,
  agents,
}: {
  versions: AgentVersionSummary[];
  selected: number;
  path: string;
  /** Display names by user id. */
  creators: Record<string, string>;
  /** Names by agent id, for a change an agent made. */
  agents: Record<string, string>;
}) {
  const t = useTranslations("AgentsPage.versionsPage");

  const what = (version: AgentVersionSummary) => {
    if (version.origin === "restore" && version.restored_from) {
      return t("restored", { number: version.restored_from });
    }
    if (version.origin === "skill") return t("skillChanged");
    if (version.origin === "migration" && version.number === 1) {
      return t("historyStart");
    }
    if (version.changes.length === 0) return t("created");
    return version.changes.map((field) => t(`fields.${field}`)).join(", ");
  };
  const who = (version: AgentVersionSummary) =>
    (version.acting_agent_id && agents[version.acting_agent_id]) ||
    creators[version.created_by];

  return (
    <nav
      aria-label={t("list")}
      className="shrink-0 overflow-hidden rounded-md border border-zinc-200 bg-white card-shadow dark:border-zinc-700 dark:bg-zinc-800 max-lg:max-h-72 max-lg:overflow-y-auto lg:w-72"
    >
      {versions.map((version) => {
        const active = version.number === selected;
        const by = version.origin === "migration" ? null : who(version);
        return (
          <Link
            key={version.number}
            href={`${path}?v=${version.number}`}
            scroll={false}
            aria-current={active ? "true" : undefined}
            className={cn(
              "block border-b border-zinc-200 px-4 py-2.5 last:border-b-0 hover:bg-muted/60 dark:border-zinc-700 dark:hover:bg-zinc-700/20",
              active && "bg-muted/60 dark:bg-zinc-700/20"
            )}
          >
            <span className="flex items-center gap-2 text-[13px] font-medium">
              {t("title", { number: version.number })}
              {version.current && (
                <Badge variant="secondary">{t("current")}</Badge>
              )}
            </span>
            <span className="mt-0.5 block text-xs text-foreground/80">
              {what(version)}
            </span>
            <span className="mt-0.5 block truncate text-xs text-muted-foreground">
              {by && `${by} · `}
              <EventTime value={version.created_at} style="dateTime" />
            </span>
          </Link>
        );
      })}
    </nav>
  );
}
