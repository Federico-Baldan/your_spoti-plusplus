// Shared chart pieces (Recharts): theme colors from CSS variables, the chart
// section with loading/empty/table states, and the tooltip.
import { useEffect, useState, type ReactNode } from "react";
import { ChartColumn as ColumnsIcon, Table2 } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";
import { Section } from "../Section";
import { ErrorState } from "../States";

export interface ChartColors {
  series: string[];
  other: string;
  grid: string;
  axis: string;
  bar: string;
  /** Ends of the bar scale: baseline and top of a plot. */
  barLo: string;
  barHi: string;
  /** The period before. */
  ghost: string;
  signal: string;
  text: string;
  muted: string;
  surface: string;
}

function readColors(): ChartColors {
  const css = getComputedStyle(document.documentElement);
  const v = (name: string) => css.getPropertyValue(name).trim();
  return {
    series: [1, 2, 3, 4, 5, 6, 7, 8].map((i) => v(`--series-${i}`)),
    other: v("--series-other"),
    grid: v("--grid"),
    axis: v("--axis"),
    bar: v("--bar"),
    barLo: v("--bar-lo"),
    barHi: v("--bar-hi"),
    ghost: v("--ghost"),
    signal: v("--signal"),
    text: v("--foreground"),
    muted: v("--muted-foreground"),
    surface: v("--background"),
  };
}

/** Current chart colors; updates when the dark class on <html> changes. */
export function useChartColors(): ChartColors {
  const [colors, setColors] = useState(readColors);
  useEffect(() => {
    const obs = new MutationObserver(() => setColors(readColors()));
    obs.observe(document.documentElement, {
      attributes: true,
      attributeFilter: ["class"],
    });
    return () => obs.disconnect();
  }, []);
  return colors;
}

/** Axis props: recessive hairlines, muted tick labels, tabular figures. */
export function axisProps(colors: ChartColors) {
  return {
    stroke: colors.axis,
    tick: {
      fill: colors.muted,
      fontSize: 12,
      style: { fontVariantNumeric: "lining-nums" },
    },
    tickLine: false,
    axisLine: { stroke: colors.axis },
  } as const;
}

export interface TableData {
  columns: string[];
  rows: (string | number)[][];
}

interface ChartCardProps {
  title: string;
  description?: ReactNode;
  actions?: ReactNode;
  loading?: boolean;
  error?: unknown;
  onRetry?: () => void;
  /** Shown instead of the chart when there is nothing to plot. */
  empty?: ReactNode;
  /** Previous data while refetching: dimmed, no skeleton. */
  stale?: boolean;
  /** Table view of the chart data (accessible twin). */
  table?: TableData;
  height?: number;
  /** The chart brings its own height (rows): height only sizes the states. */
  fit?: boolean;
  className?: string;
  children?: ReactNode;
  /** Legend row under the title (≥ 2 series). */
  legend?: ReactNode;
  /** A line under the chart, e.g. a link to more. */
  footer?: ReactNode;
}

export function ChartCard({
  title,
  description,
  actions,
  loading,
  error,
  onRetry,
  empty,
  stale,
  table,
  height = 260,
  fit,
  className,
  children,
  legend,
  footer,
}: ChartCardProps) {
  const { t } = useTranslation("charts");
  const [showTable, setShowTable] = useState(false);
  let body: ReactNode;
  if (error) body = <ErrorState error={error} retry={onRetry} />;
  else if (loading) body = <Skeleton className="w-full" style={{ height }} />;
  else if (empty)
    body = (
      <div style={{ minHeight: height }} className="flex items-center">
        {empty}
      </div>
    );
  else if (showTable && table)
    body = <DataTable data={table} maxHeight={Math.max(height, 320)} />;
  else
    body = (
      <div
        className={cn("transition-opacity", stale && "opacity-50")}
        style={fit ? undefined : { height }}
      >
        {children}
      </div>
    );

  const toggle = table && !loading && !error && !empty && (
    <button
      type="button"
      onClick={() => setShowTable((s) => !s)}
      aria-pressed={showTable}
      className="text-muted-foreground hover:text-foreground text-meta hit-44 inline-flex min-h-9 cursor-pointer items-center gap-1.5 rounded-md underline-offset-4 hover:underline"
    >
      {showTable ? (
        <ColumnsIcon className="size-4 shrink-0" aria-hidden />
      ) : (
        <Table2 className="size-4 shrink-0" aria-hidden />
      )}
      {showTable ? t("chartCard.showChart") : t("chartCard.showTable")}
    </button>
  );

  return (
    <Section
      title={title}
      description={description}
      actions={
        actions || toggle ? (
          <>
            {actions}
            {toggle}
          </>
        ) : undefined
      }
      className={className}
    >
      {legend && !loading && !error && !empty && !showTable && (
        <div className="mb-3">{legend}</div>
      )}
      <div className="min-w-0">{body}</div>
      {footer && <div className="text-ui mt-3 font-semibold">{footer}</div>}
    </Section>
  );
}

export function DataTable({
  data,
  maxHeight,
}: {
  data: TableData;
  maxHeight: number;
}) {
  return (
    // Focusable: it scrolls when there are many rows.
    <div className="overflow-auto" style={{ maxHeight }} tabIndex={0}>
      <table className="text-ui w-full">
        <thead className="bg-background sticky top-0">
          <tr>
            {data.columns.map((c, i) => (
              <th
                key={c}
                className={cn(
                  "text-meta text-muted-foreground py-1.5 pl-3 font-medium first:pl-0",
                  i === 0 ? "text-left" : "text-right",
                )}
              >
                {c}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {data.rows.map((row, r) => (
            <tr key={r} className="border-t">
              {row.map((cell, i) => (
                <td
                  key={i}
                  className={cn(
                    "tabular py-2 pl-3 first:pl-0",
                    i === 0 ? "text-left" : "text-right",
                  )}
                >
                  {cell}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

export interface TooltipRow {
  color?: string;
  /** The same key as in the legend, instead of a plain swatch. */
  mark?: KeyKind;
  label: ReactNode;
  value: ReactNode;
}

/** Tooltip box: title, then rows with value first (strong) and a color key. */
export function TooltipBox({
  title,
  rows,
  footer,
}: {
  title: ReactNode;
  rows: TooltipRow[];
  footer?: ReactNode;
}) {
  return (
    <div className="bg-popover text-popover-foreground text-ui shadow-overlay max-w-72 rounded-xl border px-3 py-2">
      <p className="text-meta text-muted-foreground mb-1">{title}</p>
      <ul className="grid gap-1">
        {rows.map((r, i) => (
          <li key={i} className="flex items-center gap-2">
            {r.mark && (
              <span
                className={cn("key shrink-0", `key-${r.mark}`)}
                aria-hidden
              />
            )}
            {r.color && (
              <span
                className="size-2.5 shrink-0 rounded-[2px]"
                style={{ background: r.color }}
                aria-hidden
              />
            )}
            <span className="tabular font-semibold">{r.value}</span>
            <span className="text-muted-foreground truncate">{r.label}</span>
          </li>
        ))}
      </ul>
      {footer && (
        <div className="text-meta text-muted-foreground mt-1">{footer}</div>
      )}
    </div>
  );
}

/** Legend: square swatch + name in text color. */
export function Legend({
  items,
}: {
  items: { color: string; label: string }[];
}) {
  const { t } = useTranslation("charts");
  return (
    <ul
      className="text-meta flex flex-wrap gap-x-4 gap-y-1"
      aria-label={t("legend")}
    >
      {items.map((i) => (
        <li key={i.label} className="flex min-w-0 items-center gap-1.5">
          <span
            className="size-2.5 shrink-0 rounded-[2px]"
            style={{ background: i.color }}
            aria-hidden
          />
          <span className="max-w-48 truncate">{i.label}</span>
        </li>
      ))}
    </ul>
  );
}

export type KeyKind =
  | "bar"
  | "ghost"
  | "mark"
  | "open"
  | "average"
  | "line"
  | "square"
  | "none"
  | "streak"
  | "weekend";

/** Legend of a column chart: what each mark means, under the plot. */
export function SeriesKey({
  items,
}: {
  items: { kind: KeyKind; label: string }[];
}) {
  const { t } = useTranslation("charts");
  return (
    <ul
      className="text-meta text-muted-foreground flex flex-wrap items-center gap-x-4 gap-y-1 font-normal"
      aria-label={t("legend")}
    >
      {items.map((i) => (
        <li key={i.label} className="flex min-w-0 items-center gap-2">
          <span className={cn("key", `key-${i.kind}`)} aria-hidden />
          {i.label}
        </li>
      ))}
    </ul>
  );
}
