const BAR = 3;
const GAP = 1;
const HEIGHT = 24;
/** The least a bar takes, so one failed task among hundreds is still seen. */
const LEAST = 2;

/**
 * A row's days as thin bars, done at the bottom and failed on top. Every row of
 * a list is given the same `max`, so bars compare across rows: a quiet one looks
 * quiet. An empty day keeps a tick on the baseline, so a gap reads as nothing,
 * not as missing data.
 */
export function SparkBars({
  points,
  max,
  label,
}: {
  points: { done: number; failed: number; title: string }[];
  /** The total a full-height bar stands for, shared by the whole list. */
  max: number;
  /** What the chart shows, for a reader who does not see it. */
  label: string;
}) {
  const width = Math.max(points.length * (BAR + GAP) - GAP, 0);
  const size = (value: number) =>
    max > 0 && value > 0 ? Math.max((value / max) * HEIGHT, LEAST) : 0;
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
        const x = index * (BAR + GAP);
        const failed = size(point.failed);
        const done = Math.min(size(point.done), HEIGHT - failed);
        return (
          <g key={index}>
            <title>{point.title}</title>
            {/* The whole column answers the pointer, not only the bar. */}
            <rect
              x={x}
              y={0}
              width={BAR + GAP}
              height={HEIGHT}
              fill="transparent"
            />
            {done + failed === 0 ? (
              <rect
                x={x}
                y={HEIGHT - 1}
                width={BAR}
                height={1}
                className="fill-muted-foreground/40"
              />
            ) : (
              <>
                <rect
                  x={x}
                  y={HEIGHT - done}
                  width={BAR}
                  height={done}
                  className="fill-chart-1"
                />
                <rect
                  x={x}
                  y={HEIGHT - done - failed}
                  width={BAR}
                  height={failed}
                  className="fill-status-danger"
                />
              </>
            )}
          </g>
        );
      })}
    </svg>
  );
}
