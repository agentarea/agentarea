import type { ReactNode } from "react";
import { useTranslations } from "next-intl";
import type { StreamSourceResponse } from "@/api/client/types.gen";
import SourceMark from "@/components/SourceMark";
import { Button } from "@/components/ui/button";
import { StatusIndicator } from "@/components/ui/status-indicator";
import WorkspaceLink from "@/components/WorkspaceLink";
import { EntityIcon } from "@/lib/entity-icons";
import { feedHref, streamFeedHref, type FeedState } from "@/lib/eventFeed";
import type { FeedSource } from "@/lib/sourceDisplay";
import { cn } from "@/lib/utils";
import { SourceState } from "../[streamId]/components/StreamSourceList";

export interface StreamListener {
  id: string;
  kind: "trigger" | "stream";
  name: string;
  /** Switched off: it is subscribed, but events start nothing. */
  off: boolean;
}

const CHIP =
  "flex h-6 min-w-0 max-w-[240px] items-center gap-1.5 rounded-md border border-border px-2 text-caption text-foreground hover:bg-muted/60";

/**
 * The chosen stream over its events: what feeds it and who takes them. A
 * source narrows the events to it, and choosing it again shows them all.
 */
export default function StreamHeader({
  streamId,
  sources,
  displays,
  listeners,
  processors,
  external,
  state,
  settings,
}: {
  streamId: string;
  sources: StreamSourceResponse[];
  displays: Record<string, FeedSource>;
  listeners: StreamListener[];
  /** How many processors read it. */
  processors: number;
  /** How many subscribers outside AgentArea it is delivered to. */
  external: number;
  state: FeedState;
  /** Opens the sources' settings. */
  settings: ReactNode;
}) {
  const t = useTranslations("EventsPage.streamPage");
  return (
    <div className="flex shrink-0 flex-wrap items-center gap-x-5 gap-y-2 border-b border-border px-4 py-2.5">
      <Group label={t("sources")}>
        {sources.length === 0 && (
          <span className="text-caption text-muted-foreground">
            {t("noSources")}
          </span>
        )}
        {sources.map((source) => {
          const display = displays[source.id];
          const chosen = state.source === source.id;
          return (
            <WorkspaceLink
              key={source.id}
              scroll={false}
              href={feedHref(state, {
                source: chosen ? undefined : source.id,
                event: undefined,
                before: undefined,
              })}
              aria-current={chosen ? "true" : undefined}
              title={chosen ? t("showAllEvents") : t("showItsEvents")}
              className={cn(CHIP, chosen && "border-ring bg-muted")}
            >
              <SourceMark
                identity={display.identity}
                hueKey={display.name}
                inline
                className="h-3.5 w-3.5"
              />
              <span className="truncate">{display.name}</span>
              {source.poll_error && <SourceState source={source} />}
            </WorkspaceLink>
          );
        })}
        {sources.length > 0 && settings}
      </Group>
      <Group label={t("listeners")}>
        {listeners.length + processors + external === 0 && (
          <span className="text-caption text-muted-foreground">
            {t("noListeners")}
          </span>
        )}
        {listeners.map((listener) => (
          <WorkspaceLink
            key={listener.id}
            href={
              listener.kind === "trigger"
                ? `/triggers/${listener.id}`
                : streamFeedHref(listener.id)
            }
            className={cn(CHIP, listener.off && "text-muted-foreground")}
          >
            <EntityIcon
              kind={listener.kind}
              className="h-3.5 w-3.5 shrink-0 text-muted-foreground"
            />
            <span className="truncate">{listener.name}</span>
            {listener.off && (
              <StatusIndicator kind="off" size="sm" className="shrink-0">
                {t("listenerOff")}
              </StatusIndicator>
            )}
          </WorkspaceLink>
        ))}
        {external > 0 && (
          <span className="text-caption text-foreground">
            {t("externalSubscribers", { count: external })}
          </span>
        )}
        {processors > 0 && (
          <Button asChild size="xs" variant="ghost">
            <WorkspaceLink href={`/events/${streamId}/processors`}>
              {t("processors")}
              <span className="tabular-nums text-muted-foreground">
                {processors}
              </span>
            </WorkspaceLink>
          </Button>
        )}
      </Group>
    </div>
  );
}

function Group({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex min-w-0 flex-wrap items-center gap-1.5">
      <span className="mr-0.5 text-caption text-muted-foreground">{label}</span>
      {children}
    </div>
  );
}
