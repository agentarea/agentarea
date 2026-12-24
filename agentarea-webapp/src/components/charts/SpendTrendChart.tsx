"use client";

import { formatMoney } from "@/lib/money";
import { DayBarsChart } from "./DayBarsChart";

/** Spend per day: one brand-blue bar each, with a money axis. */
export function SpendTrendChart({
  data,
  height,
  locale = "en",
  currency = null,
  seriesLabel = "Spend",
}: {
  data: { date: string; usd: number }[];
  height?: number | `${number}%`;
  locale?: string;
  currency?: string | null;
  seriesLabel?: string;
}) {
  return (
    <DayBarsChart
      data={data ?? []}
      series={[
        { key: "usd", label: seriesLabel, color: "hsl(var(--chart-1))" },
      ]}
      formatAxis={(v) => formatMoney(v, currency, locale, { compact: true })}
      formatValue={(v) => formatMoney(v, currency, locale)}
      height={height}
      locale={locale}
    />
  );
}
