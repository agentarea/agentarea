import type { createFormatter, DateTimeFormatOptions } from "next-intl";
import { parseUtcTimestamp } from "@/utils/dateUtils";

/**
 * next-intl's formatter: `useFormatter()` in a client component,
 * `getFormatter()` on the server. It carries the viewer's language and zone
 * (`i18n/request.ts`), so nothing here is told either.
 */
export type DateFormatter = ReturnType<typeof createFormatter>;

// On the 24-hour clock whatever the language, as schedules and the calendar.
export const DATE_FORMATS = {
  date: { dateStyle: "medium" },
  dateTime: { dateStyle: "medium", timeStyle: "short", hourCycle: "h23" },
  time: { hour: "2-digit", minute: "2-digit", hourCycle: "h23" },
  // `timeStyle: "long"` carries the zone's name.
  full: { dateStyle: "medium", timeStyle: "long", hourCycle: "h23" },
} satisfies Record<string, DateTimeFormatOptions>;

export type DateStyle = keyof typeof DATE_FORMATS;

/** A server time in the viewer's language and zone; "—" when it is not one. */
export function formatDate(
  format: DateFormatter,
  value: string | null | undefined,
  style: DateStyle = "date"
): string {
  const date = parseUtcTimestamp(value);
  return date ? format.dateTime(date, DATE_FORMATS[style]) : "—";
}

/** The full time in the viewer's zone, then in UTC unless that is the zone. */
export function utcTitle(format: DateFormatter, value: string): string {
  const date = parseUtcTimestamp(value);
  if (!date) return "—";
  const local = format.dateTime(date, DATE_FORMATS.full);
  const utc = format.dateTime(date, { ...DATE_FORMATS.full, timeZone: "UTC" });
  return local === utc ? local : `${local} · ${utc}`;
}

const UNITS: [Intl.RelativeTimeFormatUnit, number][] = [
  ["day", 86_400],
  ["hour", 3_600],
  ["minute", 60],
];

/** How long ago `iso` was, for a list: "5 min. ago", "2 days ago"; past a week, the date. */
export function relativeTime(
  format: DateFormatter,
  iso: string,
  now: Date
): string | null {
  const at = parseUtcTimestamp(iso);
  if (!at) return null;
  const seconds = Math.round((now.getTime() - at.getTime()) / 1000);
  if (seconds >= 7 * 86_400) {
    const year = (d: Date) => format.dateTime(d, { year: "numeric" });
    return format.dateTime(at, {
      month: "short",
      day: "numeric",
      ...(year(at) !== year(now) ? { year: "numeric" } : {}),
    });
  }
  for (const [unit, size] of UNITS) {
    if (Math.abs(seconds) >= size) {
      const whole = new Date(
        now.getTime() - Math.floor(seconds / size) * size * 1000
      );
      return format.relativeTime(whole, { now, unit, style: "short" });
    }
  }
  return format.relativeTime(now, { now, unit: "second", style: "short" });
}
