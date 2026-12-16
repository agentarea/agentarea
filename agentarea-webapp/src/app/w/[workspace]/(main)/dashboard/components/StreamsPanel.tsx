import { useTranslations } from "next-intl";
import { ArrowUpRight } from "lucide-react";
import type { StreamResponse } from "@/api/client";
import { BoardSectionHeader } from "@/components/board";
import { DashboardRow } from "@/components/DashboardRow";
import { StreamAvatar } from "@/components/StreamAvatar";
import { Button } from "@/components/ui/button";
import Link from "@/components/WorkspaceLink";
import { EntityIcon } from "@/lib/entity-icons";
import { isPlatformStream } from "@/lib/platformStream";
import { formatRelTime } from "./relTime";

const STREAMS_SHOWN = 5;

/** What arrived lately: the streams with the newest events, each with its last one. */
export function StreamsPanel({
  streams,
}: {
  /** null: the list did not load. */
  streams: StreamResponse[] | null;
}) {
  const t = useTranslations("DashboardPage");
  const tEvents = useTranslations("EventsPage.streams");

  const recent = (streams ?? [])
    .filter((s) => s.last_event_at)
    .toSorted((a, b) =>
      (b.last_event_at ?? "").localeCompare(a.last_event_at ?? "")
    )
    .slice(0, STREAMS_SHOWN);

  return (
    <div className="flex min-h-0 flex-col">
      <div className="border-b border-zinc-200 px-10 pb-5 pt-7 dark:border-zinc-700">
        <BoardSectionHeader
          icon={<EntityIcon kind="stream" />}
          color="hsl(var(--foreground))"
          title={t("streams")}
          meta={
            <Button
              asChild
              variant="ghost"
              size="xs"
              className="text-muted-foreground"
            >
              <Link href="/events">
                {t("allStreams")}
                <ArrowUpRight />
              </Link>
            </Button>
          }
        />
      </div>
      {recent.length === 0 ? (
        <p className="px-10 py-5 text-[13px] text-muted-foreground">
          {streams === null ? t("streamsLoadFailed") : tEvents("noEvents")}
        </p>
      ) : (
        recent.map((stream) => (
          <DashboardRow
            key={stream.id}
            href={`/events/${stream.id}`}
            status={<StreamAvatar stream={stream} size={18} />}
            title={
              isPlatformStream(stream) ? tEvents("platformName") : stream.name
            }
            detail={stream.last_event_summary}
            time={formatRelTime(stream.last_event_at ?? null, t)}
          />
        ))
      )}
    </div>
  );
}
