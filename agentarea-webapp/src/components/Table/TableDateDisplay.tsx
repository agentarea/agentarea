"use client";

import { useFormatter, useNow, type DateTimeFormatOptions } from "next-intl";

const DAY = 24 * 60 * 60 * 1000;

/** One line, 24-hour clock, as the Events feed writes a time. */
const DATE_TIME: DateTimeFormatOptions = {
  dateStyle: "medium",
  timeStyle: "short",
  hourCycle: "h23",
};
const PRECISE: DateTimeFormatOptions = {
  day: "numeric",
  month: "short",
  year: "numeric",
  hour: "2-digit",
  minute: "2-digit",
  second: "2-digit",
  fractionalSecondDigits: 3,
  hourCycle: "h23",
};
const DATE_ONLY: DateTimeFormatOptions = { dateStyle: "medium" };

interface TableDateDisplayProps {
  dateString: string;
  onlyDate?: boolean;
  /** Within the last week, say how long ago ("4 days ago") instead of the date. */
  relative?: boolean;
  /** How many days back `relative` says how long ago; 7 unless given. */
  relativeDays?: number;
  /** Time down to the millisecond, for things that happen moments apart. */
  precise?: boolean;
}

/** A table cell's date and time on one line, in the UI locale. */
export function TableDateDisplay({
  dateString,
  onlyDate,
  relative,
  relativeDays = 7,
  precise,
}: TableDateDisplayProps) {
  const format = useFormatter();
  const now = useNow({ updateInterval: relative ? 60_000 : undefined });
  if (!dateString) return "-";

  const date = new Date(dateString);
  const full = format.dateTime(date, precise ? PRECISE : DATE_TIME);
  const recent =
    relative && now.getTime() - date.getTime() < relativeDays * DAY;

  return (
    // Server and browser count "ago" from slightly different moments; the
    // browser's count replaces it on the next tick.
    <time
      suppressHydrationWarning={recent}
      dateTime={dateString}
      title={full}
      className="whitespace-nowrap text-caption text-muted-foreground"
    >
      {recent
        ? format.relativeTime(date, now)
        : onlyDate
          ? format.dateTime(date, DATE_ONLY)
          : full}
    </time>
  );
}
