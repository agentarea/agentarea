"use client";

import { DayBarsChart } from "./DayBarsChart";

/** Tasks that ended per day: done at the bottom of the bar, failed on top. */
export function TaskOutcomesChart({
  data,
  height,
  locale,
  labels,
}: {
  data: { date: string; done: number; failed: number }[];
  height?: number;
  locale: string;
  labels: { done: string; failed: string };
}) {
  const count = (value: number) => value.toLocaleString(locale);
  return (
    <DayBarsChart
      data={data}
      series={[
        { key: "done", label: labels.done, color: "hsl(var(--chart-1))" },
        {
          key: "failed",
          label: labels.failed,
          color: "hsl(var(--status-danger))",
        },
      ]}
      formatAxis={count}
      formatValue={count}
      wholeNumbers
      height={height}
      locale={locale}
    />
  );
}
