const UNITS: [Intl.RelativeTimeFormatUnit, number][] = [
  ["day", 86_400],
  ["hour", 3_600],
  ["minute", 60],
];

/** How long ago `iso` was, for a list: "5 min. ago", "2 days ago"; past a week, the date. */
export function relativeTime(
  iso: string,
  now: Date,
  locale: string
): string | null {
  const at = new Date(iso);
  if (Number.isNaN(at.getTime())) return null;
  const seconds = Math.round((now.getTime() - at.getTime()) / 1000);
  if (seconds >= 7 * 86_400) {
    return new Intl.DateTimeFormat(locale, {
      month: "short",
      day: "numeric",
      ...(at.getFullYear() !== now.getFullYear() ? { year: "numeric" } : {}),
    }).format(at);
  }
  const format = new Intl.RelativeTimeFormat(locale, {
    numeric: "auto",
    style: "short",
  });
  for (const [unit, size] of UNITS) {
    if (Math.abs(seconds) >= size) {
      return format.format(-Math.floor(seconds / size), unit);
    }
  }
  return format.format(0, "second");
}
