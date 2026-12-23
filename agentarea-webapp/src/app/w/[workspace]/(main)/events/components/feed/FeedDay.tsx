import type { ReactNode } from "react";

/** One day's rows; the last row drops its divider against the card's edge. */
export const DAY_CARD =
  "overflow-hidden rounded-lg border border-border [&>div:last-child>div]:border-b-0";

/** The day, centred between two rules, as a feed reads it. */
export function DayDivider({ children }: { children: ReactNode }) {
  return (
    <h2 className="flex items-center gap-3 text-meta font-medium uppercase tracking-wide text-muted-foreground before:h-px before:flex-1 before:bg-border after:h-px after:flex-1 after:bg-border">
      {children}
    </h2>
  );
}
