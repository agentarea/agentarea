const BAR = 3;
const GAP = 1;
const HEIGHT = 24;

/**
 * A row's days as thin bars. Every row of a list is given the same `max`, so
 * bars compare across rows: a small spender looks small. A day without spend
 * keeps a tick on the baseline, so a gap reads as nothing, not as missing data.
 */
export function SparkBars({
  points,
  max,
  label,
}: {
  points: { value: number; title: string }[];
  /** The value a full-height bar stands for, shared by the whole list. */
  max: number;
  /** What the chart shows, for a reader who does not see it. */
  label: string;
}) {
  const width = Math.max(points.length * (BAR + GAP) - GAP, 0);
  return (
    <svg
      role="img"
      aria-label={label}
      width={width}
      height={HEIGHT}
      viewBox={`0 0 ${width} ${HEIGHT}`}
      className="inline-block align-middle"
    >
      {points.map((point, index) => {
        const height =
          max > 0 && point.value > 0
            ? Math.max((point.value / max) * HEIGHT, 2)
            : 1;
        const x = index * (BAR + GAP);
        return (
          <g key={index}>
            <title>{point.title}</title>
            {/* The whole column answers the pointer, not only the bar. */}
            <rect x={x} y={0} width={BAR + GAP} height={HEIGHT} fill="transparent" />
            <rect
              x={x}
              y={HEIGHT - height}
              width={BAR}
              height={height}
              rx={height > 2 ? 1 : 0}
              className={
                point.value > 0 ? "fill-chart-1" : "fill-muted-foreground/40"
              }
            />
          </g>
        );
      })}
    </svg>
  );
}
