import type { ReactNode } from "react";
import { useTranslations } from "next-intl";
import { Activity, ChevronRight } from "lucide-react";
import { StreamAvatar } from "@/components/StreamAvatar";
import WorkspaceLink from "@/components/WorkspaceLink";
import { feedHref, streamFeedHref } from "@/lib/eventFeed";
import { isPlatformStream } from "@/lib/platformStream";
import { cn } from "@/lib/utils";

export interface RailStream {
  id: string;
  name: string;
  kind: string;
  /** Null: nothing has arrived on it. */
  lastEventAt: string | null;
}

/**
 * Where the feed's events come from: all of them, the agents' own tasks, then
 * the workspace's streams, the ones that heard something lately first. Choosing
 * one narrows the feed beside it. Streams nothing has arrived on fold away.
 */
export default function EventsRail({
  streams,
  counts,
  chosen,
}: {
  streams: RailStream[];
  /** Events kept per stream; null when they could not be counted. */
  counts: Record<string, number> | null;
  chosen: string | undefined;
}) {
  const t = useTranslations("EventsPage.rail");
  const own = streams.filter((s) => !isPlatformStream(s));
  const heard = own
    .filter((s) => s.lastEventAt)
    .toSorted((a, b) =>
      (b.lastEventAt ?? "").localeCompare(a.lastEventAt ?? "")
    );
  const quiet = own.filter((s) => !s.lastEventAt);
  const total = counts && Object.values(counts).reduce((sum, n) => sum + n, 0);
  const item = (stream: RailStream) => (
    <RailItem
      key={stream.id}
      href={streamFeedHref(stream.id)}
      icon={<StreamAvatar stream={stream} size={20} />}
      name={stream.name}
      count={counts?.[stream.id]}
      active={stream.id === chosen}
    />
  );

  return (
    <nav
      aria-label={t("label")}
      className="hidden w-[232px] shrink-0 flex-col gap-0.5 overflow-y-auto border-r border-border px-2 py-3 md:flex"
    >
      <RailItem
        href={feedHref({})}
        icon={<Activity className="h-4 w-4 text-muted-foreground" />}
        name={t("all")}
        count={total ?? undefined}
        active={chosen === undefined}
      />
      {streams.filter(isPlatformStream).map(item)}
      {own.length > 0 && (
        <h2 className="px-2 pb-1 pt-4 text-meta uppercase tracking-wide text-muted-foreground">
          {t("streams")}
        </h2>
      )}
      {heard.map(item)}
      {quiet.length > 0 && (
        <details
          className="group"
          open={heard.length === 0 || quiet.some((s) => s.id === chosen)}
        >
          <summary className="flex cursor-pointer list-none items-center gap-2 rounded-md px-2 py-1.5 text-compact text-muted-foreground hover:bg-muted/60 [&::-webkit-details-marker]:hidden">
            <span className="grid h-5 w-5 place-items-center">
              <ChevronRight className="h-3.5 w-3.5 transition-transform group-open:rotate-90" />
            </span>
            <span className="min-w-0 flex-1 truncate">{t("quiet")}</span>
            <span className="text-caption tabular-nums">{quiet.length}</span>
          </summary>
          <div className="flex flex-col gap-0.5">{quiet.map(item)}</div>
        </details>
      )}
    </nav>
  );
}

function RailItem({
  href,
  icon,
  name,
  count,
  active,
}: {
  href: string;
  icon: ReactNode;
  name: string;
  count: number | undefined;
  active: boolean;
}) {
  return (
    <WorkspaceLink
      href={href}
      scroll={false}
      aria-current={active ? "page" : undefined}
      title={name}
      className={cn(
        "flex min-w-0 items-center gap-2 rounded-md px-2 py-1.5 text-compact text-foreground",
        active ? "bg-muted font-medium" : "hover:bg-muted/60"
      )}
    >
      <span className="grid h-5 w-5 shrink-0 place-items-center">{icon}</span>
      <span className="min-w-0 flex-1 truncate">{name}</span>
      {count !== undefined && (
        <span className="shrink-0 text-caption font-normal tabular-nums text-muted-foreground">
          {count}
        </span>
      )}
    </WorkspaceLink>
  );
}
