"use client";

import {
  Bar,
  BarChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";

const fmtDateShort = (iso: string, locale: string) => {
  const d = new Date(iso + "T00:00:00Z");
  return d.toLocaleDateString(locale, {
    month: "short",
    day: "numeric",
    timeZone: "UTC",
  });
};

export type DaySeries = {
  /** The key of `data` this series reads. */
  key: string;
  label: string;
  /** A CSS colour, from the theme's tokens. */
  color: string;
};

/**
 * One bar per day with horizontal gridlines, a value axis and a date axis, so a
 * day unlike the others stands out. Several series stack into one bar, first at
 * the bottom. Hovering shows the day. Distinct from the inline `Sparkline`.
 *
 * `locale` is passed explicitly (rather than read from browser defaults) so the
 * month labels follow the app's active language, not the OS locale.
 */
export function DayBarsChart({
  data,
  series,
  formatAxis,
  formatValue,
  wholeNumbers = false,
  height = 190,
  locale = "en",
}: {
  data: ({ date: string } & Record<string, string | number>)[];
  series: DaySeries[];
  formatAxis: (value: number) => string;
  formatValue: (value: number) => string;
  /** Counts have no half on the axis. */
  wholeNumbers?: boolean;
  height?: number | `${number}%`;
  locale?: string;
}) {
  return (
    <ResponsiveContainer width="100%" height={height}>
      <BarChart
        data={data}
        margin={{ top: 10, right: 8, bottom: 0, left: 24 }}
        barCategoryGap="18%"
      >
        <CartesianGrid
          vertical={false}
          stroke="currentColor"
          strokeOpacity={0.12}
          className="text-muted-foreground"
        />
        <YAxis
          domain={[0, "auto"]}
          tickCount={3}
          allowDecimals={!wholeNumbers}
          tickFormatter={(v) => formatAxis(Number(v))}
          tick={{ fontSize: "var(--font-size-meta)", fill: "currentColor" }}
          axisLine={false}
          tickLine={false}
          width="auto"
          className="font-sans text-muted-foreground"
        />
        <XAxis
          dataKey="date"
          tickFormatter={(v) => fmtDateShort(String(v), locale)}
          tick={{ fontSize: "var(--font-size-meta)", fill: "currentColor" }}
          axisLine={false}
          tickLine={false}
          interval="preserveStartEnd"
          minTickGap={44}
          className="font-sans text-muted-foreground"
        />
        <Tooltip
          contentStyle={{
            background: "hsl(var(--popover))",
            border: "1px solid hsl(var(--border))",
            borderRadius: 9,
            fontSize: "var(--font-size-compact)",
            lineHeight: "var(--line-height-compact)",
            padding: "7px 10px",
            boxShadow: "0 8px 28px hsl(var(--palette-neutral-975) / 0.12)",
          }}
          labelStyle={{
            color: "hsl(var(--muted-foreground))",
            fontSize: "var(--font-size-meta)",
          }}
          itemStyle={{ color: "hsl(var(--foreground))", fontWeight: 600 }}
          labelFormatter={(label) => fmtDateShort(String(label), locale)}
          formatter={(v, name) => [formatValue(Number(v)), name]}
          cursor={{ fill: "hsl(var(--chart-1))", fillOpacity: 0.08 }}
        />
        {series.map(({ key, label, color }, index) => (
          <Bar
            key={key}
            dataKey={key}
            name={label}
            stackId="day"
            fill={color}
            radius={index === series.length - 1 ? [3, 3, 0, 0] : 0}
            isAnimationActive={false}
          />
        ))}
      </BarChart>
    </ResponsiveContainer>
  );
}
