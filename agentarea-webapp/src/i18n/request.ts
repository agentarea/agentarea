import { getRequestConfig } from "next-intl/server";
import { cookies, headers } from "next/headers";
import { readUiPrefs } from "@/lib/ui-prefs-server";

export default getRequestConfig(async () => ({
  ...(await localeAndMessages()),
  // Every date is drawn in the viewer's zone, which the browser writes to the
  // UI prefs cookie (TimeZoneSync); UTC until it has.
  timeZone: (await readUiPrefs()).timeZone ?? "UTC",
  // One "now" per request, handed to the client provider, so a relative time
  // ("14 seconds ago") hydrates with the text the server rendered.
  now: new Date(),
}));

async function localeAndMessages() {
  // First try to get locale from cookies
  const cookieStore = await cookies();
  const cookieLocale = cookieStore.get("NEXT_LOCALE")?.value;

  // If no locale in cookies, get from browser preferences
  if (!cookieLocale) {
    const headersList = await headers();
    const acceptLanguage = headersList.get("accept-language");
    const browserLocale = acceptLanguage?.split(",")[0]?.split("-")[0] || "en";

    try {
      // Try to import messages for browser locale
      const messages = (await import(`../../messages/${browserLocale}.json`))
        .default;
      return {
        locale: browserLocale,
        messages,
      };
    } catch {
      // If messages for browser locale don't exist, fall back to 'en'
      return {
        locale: "en",
        messages: (await import(`../../messages/en.json`)).default,
      };
    }
  }

  return {
    locale: cookieLocale,
    messages: (await import(`../../messages/${cookieLocale}.json`)).default,
  };
}
