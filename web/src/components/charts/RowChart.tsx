import { useId, type ReactNode } from "react";
import { formatNumber } from "@/lib/format";
import { cn } from "@/lib/utils";
import { ChartTip } from "./ChartTip";
import { TooltipBox } from "./chart-kit";
import { DIMMED } from "./marks";
import { useMarks } from "./use-marks";

export interface Row {
  id: string;
  /** The name as shown: usually a link. */
  name: ReactNode;
  /** The name as text. */
  label: string;
  values: number[];
  total: number;
}

interface Props {
  rows: Row[];
  /** Areas for a continuous scale (hours, genres), columns for periods. */
  kind: "area" | "columns";
  /** Name of the chart. */
  label: string;
  /** One name per value, e.g. "January 2026". */
  buckets: string[];
  /** Labels under the last row, at value positions. */
  ticks: {
    at: number;
    text: string;
    /** For narrow screens, where the full text does not fit. */
    short?: string;
  }[];
  /** One value with its unit, e.g. "42 plays". */
  format: (v: number) => string;
  /** The total at the right of a row (default: the number). */
  formatTotal?: (v: number) => string;
}

/** Height of the plot of one row. */
const H = 42;

const GRID =
  "grid grid-cols-[minmax(0,1fr)_auto] items-end gap-x-3 @lg:grid-cols-[11rem_minmax(0,1fr)_5rem]";

/**
 * One small chart per item on a shared scale: the row says who it is, the
 * colour says how much.
 */
export function RowChart({
  rows,
  kind,
  label,
  buckets,
  ticks,
  format,
  formatTotal = formatNumber,
}: Props) {
  const id = `rows-${useId().replace(/[^\w-]/g, "")}`;
  const n = buckets.length;
  const max = Math.max(1, ...rows.flatMap((r) => r.values));
  const { root, active, mark } = useMarks(rows.length, n);
  // An area needs a few points to have a shape.
  const area = kind === "area" && n > 2;
  const y = (v: number) => H - (v / max) * (H - 3);

  return (
    <div ref={root} className="@container relative">
      <ul aria-label={label}>
        {rows.map((r, row) => (
          <li key={r.id} className={cn(GRID, "mt-3 first:mt-0")}>
            <div className="text-ui truncate font-semibold" title={r.label}>
              {r.name}
            </div>
            <div className="tabular text-ui order-2 text-right font-semibold @lg:order-3">
              {formatTotal(r.total)}
            </div>
            <div
              className="border-axis relative order-3 col-span-2 flex border-b @lg:order-2 @lg:col-span-1"
              style={{ height: H }}
            >
              {area && <Area id={`${id}-${row}`} values={r.values} y={y} />}
              {r.values.map((v, col) => {
                const on = active?.row === row && active.col === col;
                return (
                  <div
                    key={col}
                    {...mark(row, col)}
                    aria-label={`${r.label}, ${buckets[col]}: ${format(v)}`}
                    className="focus-visible:outline-ring relative flex h-full min-w-0 flex-1 items-end justify-center rounded-xs focus-visible:outline-2"
                  >
                    {!area && v > 0 && (
                      <span
                        className="chart-mark w-[62%] max-w-[26px] rounded-t-[4px]"
                        style={{
                          height: Math.max(2, (v / max) * (H - 3)),
                          // One scale for the row: the same height is the
                          // same colour in every column.
                          background: `linear-gradient(0deg, var(--bar-lo), var(--bar-hi)) bottom / 100% ${H}px no-repeat`,
                          opacity: active && !on ? DIMMED : 1,
                        }}
                      />
                    )}
                    {area && on && (
                      <>
                        <span className="bg-muted-foreground absolute inset-y-0 w-px" />
                        <span
                          className="bg-foreground absolute size-2 rounded-full"
                          style={{ bottom: H - y(v) - 4 }}
                        />
                      </>
                    )}
                  </div>
                );
              })}
            </div>
          </li>
        ))}
      </ul>
      <div className={cn(GRID, "mt-1")} aria-hidden>
        <span className="hidden @lg:block" />
        <div className="text-meta text-muted-foreground col-span-2 flex @lg:col-span-1">
          {Array.from({ length: n }, (_, i) => {
            const tick = ticks.find((t) => t.at === i);
            return (
              <span
                key={i}
                className="flex min-w-0 flex-1 justify-center whitespace-nowrap"
              >
                {tick?.short !== undefined ? (
                  <>
                    <span className="@lg:hidden">{tick.short}</span>
                    <span className="hidden @lg:inline">{tick.text}</span>
                  </>
                ) : (
                  tick?.text
                )}
              </span>
            );
          })}
        </div>
      </div>
      {active && rows[active.row] && (
        <ChartTip x={active.x} y={active.y}>
          <TooltipBox
            title={`${rows[active.row]!.label}, ${buckets[active.col]}`}
            rows={[
              {
                color: "var(--bar)",
                value: format(rows[active.row]!.values[active.col] ?? 0),
                label: "",
              },
            ]}
          />
        </ChartTip>
      )}
    </div>
  );
}

/** The soft line and wash behind the hit cells of a row. */
function Area({
  id,
  values,
  y,
}: {
  id: string;
  values: number[];
  y: (v: number) => number;
}) {
  const n = values.length;
  const points = values.map((v, i) => [i * 100 + 50, y(v)] as const);
  const line = points
    .map(([x, py], i) => {
      if (i === 0) return `M${x} ${py}`;
      return `C${points[i - 1]![0] + 50} ${points[i - 1]![1]} ${x - 50} ${py} ${x} ${py}`;
    })
    .join("");
  return (
    <svg
      viewBox={`0 0 ${n * 100} ${H}`}
      preserveAspectRatio="none"
      className="pointer-events-none absolute inset-0 h-full w-full overflow-visible"
      aria-hidden
    >
      <defs>
        <linearGradient
          id={id}
          gradientUnits="userSpaceOnUse"
          x1="0"
          y1={H}
          x2="0"
          y2="0"
        >
          <stop offset="0" stopColor="var(--bar-lo)" />
          <stop offset="1" stopColor="var(--bar-hi)" />
        </linearGradient>
      </defs>
      <path
        d={`${line}L${points[n - 1]![0]} ${H}L50 ${H}z`}
        fill={`url(#${id})`}
        fillOpacity={0.45}
      />
      <path
        d={line}
        fill="none"
        stroke="var(--bar)"
        strokeWidth={2}
        strokeLinejoin="round"
        vectorEffect="non-scaling-stroke"
      />
    </svg>
  );
}
