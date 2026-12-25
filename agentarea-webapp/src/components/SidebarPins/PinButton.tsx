"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import { Pin } from "lucide-react";
import type { SidebarPin } from "@/api/client/types.gen";
import { Button } from "@/components/ui/button";
import { useSidebarPins } from "./SidebarPinsProvider";

/** A small pin: filled while `pin` is in the person's sidebar; a click toggles it. */
export function PinButton({ pin }: { pin: SidebarPin }) {
  const t = useTranslations("AppsPage");
  const { isPinned, toggle } = useSidebarPins();
  const [busy, setBusy] = useState(false);
  const pinned = isPinned(pin);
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
          await toggle(pin);
        } finally {
          setBusy(false);
        }
      }}
    >
      <Pin className={pinned ? "fill-current text-primary" : undefined} />
    </Button>
  );
}
