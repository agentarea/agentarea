"use client";

import { useFormatter } from "next-intl";
import { formatDate, utcTitle, type DateStyle } from "@/lib/dates";

/** A time in the viewer's zone, its full form and UTC in the tooltip. */
export default function EventTime({
  value,
  style,
  className,
}: {
  value: string;
  style: DateStyle;
  className?: string;
}) {
  const format = useFormatter();
  return (
    <time
      dateTime={value}
      title={utcTitle(format, value)}
      className={className}
      suppressHydrationWarning
    >
      {formatDate(format, value, style)}
    </time>
  );
}
