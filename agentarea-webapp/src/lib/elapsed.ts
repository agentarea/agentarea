/**
 * How long a run took, as a person reads it: "45 sec", "20 min", "1 hr 5 min".
 * Seconds stop mattering past a minute and minutes past a day.
 */
export function formatElapsed(ms: number, locale: string = "en"): string {
  const unit = (value: number, name: "second" | "minute" | "hour" | "day") =>
    new Intl.NumberFormat(locale, {
      style: "unit",
      unit: name,
      unitDisplay: "short",
      maximumFractionDigits: 0,
    }).format(value);
  const seconds = Math.max(0, Math.round(ms / 1000));
  if (seconds < 60) return unit(seconds, "second");
  const minutes = Math.round(seconds / 60);
  if (minutes < 60) return unit(minutes, "minute");
  const hours = Math.floor(minutes / 60);
  if (hours < 24) {
    const rest = minutes % 60;
    return rest
      ? `${unit(hours, "hour")} ${unit(rest, "minute")}`
      : unit(hours, "hour");
  }
  const days = Math.floor(hours / 24);
  const rest = hours % 24;
  return rest
    ? `${unit(days, "day")} ${unit(rest, "hour")}`
    : unit(days, "day");
}

/**
 * A backend duration in milliseconds: seconds as a number, or as text such as
 * "1207.8s"; null when it is neither.
 */
export function parseSeconds(value: unknown): number | null {
  if (typeof value === "number")
    return Number.isFinite(value) ? value * 1000 : null;
  const match =
    typeof value === "string"
      ? value.trim().match(/^(\d+(?:\.\d+)?)\s*s?$/)
      : null;
  return match ? Number(match[1]) * 1000 : null;
}
