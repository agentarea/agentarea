"use client";

import type { ComponentProps } from "react";
import { useTranslations } from "next-intl";
import { Settings2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  Sheet,
  SheetContent,
  SheetTitle,
  SheetTrigger,
} from "@/components/ui/sheet";
import StreamSourceList from "../[streamId]/components/StreamSourceList";

/** The stream's sources in a panel at the side: address, senders, delete. */
export default function StreamSourcesSheet(
  props: ComponentProps<typeof StreamSourceList>
) {
  const t = useTranslations("EventsPage.streamPage");
  return (
    <Sheet>
      <SheetTrigger asChild>
        <Button
          size="xs"
          variant="ghost"
          aria-label={t("sourceSettings")}
          title={t("sourceSettings")}
          className="h-6 w-6 p-0 text-muted-foreground"
        >
          <Settings2 />
        </Button>
      </SheetTrigger>
      <SheetContent
        aria-describedby={undefined}
        side="right"
        className="flex w-full flex-col overflow-hidden p-0 sm:max-w-md"
      >
        <SheetTitle className="border-b border-border px-4 py-3 text-section-title">
          {t("sources")}
        </SheetTitle>
        <div className="min-h-0 flex-1 overflow-y-auto">
          <StreamSourceList {...props} />
        </div>
      </SheetContent>
    </Sheet>
  );
}
