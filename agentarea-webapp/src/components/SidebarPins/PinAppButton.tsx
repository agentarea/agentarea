"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import { Pin } from "lucide-react";
import { Button } from "@/components/ui/button";
import type { PinnableApp } from "@/lib/sidebarPins";
import { useSidebarPins } from "./SidebarPinsProvider";

/** A small pin: filled while the app is in the person's sidebar; a click toggles it. */
export function PinAppButton({ app }: { app: PinnableApp }) {
  const t = useTranslations("AppsPage");
  const { isPinned, toggle } = useSidebarPins();
  const [busy, setBusy] = useState(false);
  const pinned = isPinned(app);
  const label = pinned ? t("unpin") : t("pin");
  return (
    <Button
      type="button"
      size="xs"
      variant="ghost"
      className="w-6 px-0 text-muted-foreground hover:text-foreground"
      aria-label={label}
      aria-pressed={pinned}
      title={label}
      disabled={busy}
      onClick={async () => {
        setBusy(true);
        try {
          await toggle(app);
        } finally {
          setBusy(false);
        }
      }}
    >
      <Pin className={pinned ? "fill-current text-primary" : undefined} />
    </Button>
  );
}
