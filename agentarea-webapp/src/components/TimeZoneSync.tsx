"use client";

import { useEffect } from "react";
import { useTimeZone } from "next-intl";
import { useRouter } from "next/navigation";
import { updateUiPrefs } from "@/lib/ui-prefs-client";

/**
 * Every date the app shows is drawn in the zone next-intl is configured with
 * (`i18n/request.ts`, from the UI prefs cookie). The server cannot know the
 * viewer's zone, so the browser tells it: when its own differs, it is written
 * to the cookie and the page is drawn again in it, once.
 */
export default function TimeZoneSync() {
  const configured = useTimeZone();
  const router = useRouter();
  useEffect(() => {
    const actual = Intl.DateTimeFormat().resolvedOptions().timeZone;
    if (!actual || actual === configured) return;
    updateUiPrefs({ timeZone: actual });
    router.refresh();
  }, [configured, router]);
  return null;
}
