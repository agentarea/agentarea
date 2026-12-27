"use client";

import { useRef, type ReactNode } from "react";
import { useTranslations } from "next-intl";
import { InfoPanelShell } from "@/components/InfoPanel";
import { Sheet, SheetContent, SheetTitle } from "@/components/ui/sheet";
import type { SourceType } from "@/lib/sourceTypes";
import FeedEventPanel from "./FeedEventPanel";
import { useFeedSelection } from "./FeedSelection";
import { FeedEventPanelSkeleton } from "./FeedSkeleton";

/**
 * The open event in a sheet over the feed, below the page's toolbar and set in
 * from the card's edges, so it reads as lying on top and leaves the page's
 * controls in reach. The feed keeps its width and stays live under it: another row opens in the same sheet, Escape or the cross
 * closes it. An event picked a moment ago shows its skeleton until it is read.
 */
export default function FeedEventSidePanel({
  streams,
  sourceTypes,
  children,
}: {
  streams: { id: string; name: string }[];
  sourceTypes: SourceType[];
  /** The server's panel for the event the URL came with. */
  children: ReactNode;
}) {
  const t = useTranslations("EventsPage.panel");
  const {
    selected: shown,
    detail,
    serverRendered,
    select,
    reload,
  } = useFeedSelection();

  const body = shown && (
    <InfoPanelShell key={shown} className="border-l-0">
      {detail ? (
        <FeedEventPanel
          eventId={shown}
          event={"event" in detail ? detail.event : null}
          error={"error" in detail ? detail.error : undefined}
          onRetry={reload}
          streams={streams}
          sourceTypes={sourceTypes}
        />
      ) : serverRendered ? (
        children
      ) : (
        <FeedEventPanelSkeleton />
      )}
    </InfoPanelShell>
  );
  // The sheet slides out with the event it had, not empty.
  const last = useRef(body);
  if (body) last.current = body;

  return (
    <Sheet
      modal={false}
      open={shown !== null}
      onOpenChange={(open) => {
        if (!open) select(null);
      }}
    >
      <SheetContent
        aria-describedby={undefined}
        side="right"
        hideOverlay
        disableOutsideClose
        onOpenAutoFocus={(e) => e.preventDefault()}
        className="flex w-full flex-col overflow-hidden p-0 shadow-2xl sm:bottom-6 sm:right-6 sm:top-[102px] sm:max-w-[640px] sm:rounded-lg"
      >
        <SheetTitle className="sr-only">{t("title")}</SheetTitle>
        {body || last.current}
      </SheetContent>
    </Sheet>
  );
}
