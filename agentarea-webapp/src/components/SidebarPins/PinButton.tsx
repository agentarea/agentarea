"use client";

import { Fragment, useState } from "react";
import { useTranslations } from "next-intl";
import { Pin } from "lucide-react";
import type { SidebarPin } from "@/api/client/types.gen";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { PIN_PLACES } from "@/lib/sidebarPins";
import { useSidebarPins } from "./SidebarPinsProvider";

/** A small pin, filled while `pin` is anywhere: opens the places to keep it in. */
export function PinButton({ pin }: { pin: Omit<SidebarPin, "place"> }) {
  const t = useTranslations("AppsPage");
  const { canShare, isPinned, toggle } = useSidebarPins();
  const [busy, setBusy] = useState(false);
  const pinned = PIN_PLACES.some(
    (place) =>
      isPinned("mine", { ...pin, place }) ||
      isPinned("shared", { ...pin, place })
  );
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          type="button"
          size="xs"
          variant="ghost"
          className="w-6 px-0 text-muted-foreground hover:text-foreground"
          aria-label={t("pin")}
          title={t("pin")}
        >
          <Pin className={pinned ? "fill-current text-primary" : undefined} />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        {(canShare ? (["mine", "shared"] as const) : (["mine"] as const)).map(
          (whose) => (
            <Fragment key={whose}>
              {whose === "shared" && <DropdownMenuSeparator />}
              <DropdownMenuLabel>{t(`pinFor.${whose}`)}</DropdownMenuLabel>
              {PIN_PLACES.map((place) => (
                <DropdownMenuCheckboxItem
                  key={place}
                  checked={isPinned(whose, { ...pin, place })}
                  disabled={busy}
                  onSelect={(event) => event.preventDefault()}
                  onCheckedChange={async () => {
                    setBusy(true);
                    try {
                      await toggle(whose, { ...pin, place });
                    } finally {
                      setBusy(false);
                    }
                  }}
                >
                  {t(`pinPlace.${place}`)}
                </DropdownMenuCheckboxItem>
              ))}
            </Fragment>
          )
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
