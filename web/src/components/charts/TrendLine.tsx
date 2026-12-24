import { useTranslation } from "react-i18next";
import { ChartTip } from "./ChartTip";
import { TooltipBox } from "./chart-kit";
import { useMarks } from "./use-marks";

const H = 64;

/** A quiet line for a figure that barely moves: its end, lowest and highest. */
export function TrendLine({
  values,
  buckets,
  format,
}: {
  values: number[];
  /** One name per value. */
  buckets: string[];
  format: (v: number) => string;
}) {
  const { t } = useTranslation("charts");
  const n = values.length;
  const low = Math.min(...values);
  const high = Math.max(...values);
  const pad = (high - low) * 0.15 || 1;
  const y = (v: number) =>
    H - 6 - ((v - low + pad) / (high - low + 2 * pad)) * (H - 12);
  const { root, active, mark } = useMarks(1, n);
  const line = values
    .map((v, i) => `${i ? "L" : "M"}${i * 100 + 50} ${y(v).toFixed(2)}`)
    .join("");
  const dot = (v: number, i: number) => ({
    left: `${((i + 0.5) / n) * 100}%`,
    top: y(v),
  });

  return (
    <div ref={root} className="relative">
      <div className="relative" style={{ height: H }}>
        <svg
          viewBox={`0 0 ${n * 100} ${H}`}
          preserveAspectRatio="none"
          className="pointer-events-none absolute inset-0 h-full w-full overflow-visible"
          aria-hidden
        >
          {n > 1 && (
            <>
              <path
                d={`${line}L${n * 100 - 50} ${H}L50 ${H}z`}
                fill="var(--bar)"
                fillOpacity={0.12}
              />
              <path
                d={line}
                fill="none"
                stroke="var(--bar)"
                strokeWidth={2}
                strokeLinejoin="round"
                strokeLinecap="round"
                vectorEffect="non-scaling-stroke"
              />
            </>
          )}
        </svg>
        <span
          aria-hidden
          className="bg-signal absolute size-2.5 -translate-1/2 rounded-full"
          style={dot(values[n - 1]!, n - 1)}
        />
        {active && (
          <span
            aria-hidden
            className="bg-foreground absolute size-2 -translate-1/2 rounded-full"
            style={dot(values[active.col]!, active.col)}
          />
        )}
        <div className="absolute inset-0 flex">
          {values.map((v, i) => (
            <span
              key={i}
              {...mark(0, i)}
              aria-label={`${buckets[i]}: ${format(v)}`}
              className="focus-visible:outline-ring min-w-0 flex-1 rounded-xs focus-visible:outline-2"
            />
          ))}
        </div>
      </div>
      <p className="text-meta text-muted-foreground tabular mt-1 flex justify-between gap-4">
        <span>{t("trend.low", { value: format(low) })}</span>
        <span>{t("trend.high", { value: format(high) })}</span>
      </p>
      {active && (
        <ChartTip x={active.x} y={active.y}>
          <TooltipBox
            title={buckets[active.col]}
            rows={[{ value: format(values[active.col]!), label: "" }]}
          />
        </ChartTip>
      )}
    </div>
  );
}
