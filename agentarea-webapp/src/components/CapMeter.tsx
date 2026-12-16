import { cn } from "@/lib/utils";

/** Text tone for a share of the cap. */
export function capTone(pct: number) {
  if (pct >= 100) return "text-status-danger";
  if (pct >= 80) return "text-status-attention";
  return "text-muted-foreground";
}

function barTone(pct: number) {
  if (pct >= 100) return "bg-status-danger";
  if (pct >= 80) return "bg-status-attention";
  return "bg-chart-1";
}

/** How much of the cap is spent. */
export function CapMeter({
  pct,
  className,
}: {
  pct: number;
  className?: string;
}) {
  return (
    <div
      className={cn("h-[5px] overflow-hidden rounded-full bg-muted", className)}
    >
      <div
        className={cn("h-full rounded-full", barTone(pct))}
        style={{ width: `${Math.min(100, Math.max(0, pct))}%` }}
      />
    </div>
  );
}
