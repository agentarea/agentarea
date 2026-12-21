import { useFormatter, useTranslations } from "next-intl";
import { formatDistanceToNow } from "date-fns";

/** Parse server timestamps, treating offsetless ISO date-times as UTC. */
export function parseUtcTimestamp(
  value: string | null | undefined
): Date | null {
  if (!value) return null;
  const offsetlessIsoDateTime =
    /^\d{4}-\d{2}-\d{2}T/i.test(value) &&
    !/(?:Z|[+-]\d{2}(?::?\d{2})?)$/i.test(value);
  const date = new Date(offsetlessIsoDateTime ? `${value}Z` : value);
  return Number.isNaN(date.getTime()) ? null : date;
}

export const getValidTimestamp = (timestamp?: string | null): number | null =>
  parseUtcTimestamp(timestamp)?.getTime() ?? null;

export const formatRelativeTime = (
  timestamp?: string | null,
  fallback = "-"
): string => {
  const time = getValidTimestamp(timestamp);
  if (time === null) {
    return fallback;
  }

  return formatDistanceToNow(new Date(time), { addSuffix: true });
};

// Hook: "Today at 14:05", "Yesterday at 09:30", else the date, in the
// viewer's language and zone.
export const useFormatTimestamp = (): ((timestamp: string) => string) => {
  const t = useTranslations("Common");
  const format = useFormatter();

  return (timestamp: string): string => {
    const date = parseUtcTimestamp(timestamp);
    if (!date) return "—";
    const day = (d: Date) =>
      format.dateTime(d, { year: "numeric", month: "2-digit", day: "2-digit" });
    const now = new Date();
    const time = format.dateTime(date, {
      hour: "2-digit",
      minute: "2-digit",
      hourCycle: "h23",
    });
    if (day(date) === day(now)) return `${t("today")} ${t("at")} ${time}`;
    if (day(date) === day(new Date(now.getTime() - 86_400_000))) {
      return `${t("yesterday")} ${t("at")} ${time}`;
    }
    return `${format.dateTime(date, { dateStyle: "medium" })} ${t("at")} ${time}`;
  };
};
