import { useEffect, useId, useState } from "react";
import {
  Bar,
  BarChart,
  CartesianGrid,
  LabelList,
  Line,
  LineChart,
  ReferenceLine,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
  type TooltipContentProps,
} from "recharts";
import { useTranslation } from "react-i18next";
import { DateFormatter } from "@/lib/date";
import { formatCompact } from "@/lib/format";
import { formatBucketLong, type SeriesPoint } from "@/lib/stats";
import {
  axisLabel,
  axisTicks,
  currentBucket,
  valueLabels,
  type PreviousColumn,
} from "@/lib/time-axis";
import { TooltipBox, axisProps, useChartColors } from "./chart-kit";
import { compareLayout } from "./compare-layout";
import { Column, PreviousMark, TideScale, type BarBox } from "./recharts-marks";

interface Props {
  data: (SeriesPoint & { y: number })[];
  /** Y axis tick text. */
  yFormat?: (v: number) => string;
  /** Tooltip value text. */
  valueFormat: (v: number) => string;
  /** Tooltip row label, e.g. "Songs". */
  valueLabel: string;
  /** Y domain (default from 0). */
  domain?: [number | "auto" | "dataMin", number | "auto" | "dataMax"];
  /** Points instead of columns: for values without a meaningful zero. */
  points?: boolean;
  /** No value axis: the columns carry their own numbers. */
  hideYAxis?: boolean;
  /** The period before, by position (lib/time-axis previousColumns). */
  previous?: (PreviousColumn | undefined)[];
  /** Height of the dashed average line. */
  average?: number | null;
  /** Says whether the period before is a mark instead of its own column. */
  onMarked?: (marked: boolean) => void;
}

type Datum = SeriesPoint & { y: number; before?: number };

const Y_WIDTH = 44;

/** A column of this chart: its datum comes with the geometry. */
type Box = BarBox & { payload?: Datum };

/**
 * One value over time: columns in the two-stop bar scale, each with the period
 * before as an outlined column beside it (a mark at its height where the slots
 * are too thin), the running bucket outlined.
 */
export function TimeSeriesChart({
  data,
  yFormat = formatCompact,
  valueFormat,
  valueLabel,
  domain = [0, "auto"],
  points,
  hideYAxis,
  previous,
  average,
  onMarked,
}: Props) {
  const { t } = useTranslation("charts");
  const colors = useChartColors();
  const gradient = `tide-${useId().replace(/[^\w-]/g, "")}`;
  const ax = axisProps(colors);
  const [width, setWidth] = useState(0);
  const current = currentBucket(data);
  const plot = Math.max(0, width - (hideYAxis ? 4 : Y_WIDTH + 4));
  const step = plot / (data.length || 1);
  const compared = !points && Boolean(previous?.length);
  const layout = compared && width > 0 ? compareLayout(step) : undefined;
  const pair = layout?.mode === "pair" ? layout : undefined;
  const marked = layout?.mode === "mark";
  // Thin slots keep more of their width, or the columns vanish.
  const barWidth =
    pair?.width ?? Math.max(2, Math.min(34, step * (step < 14 ? 0.7 : 0.52)));
  useEffect(() => onMarked?.(marked), [marked, onMarked]);
  const longest = Math.max(0, ...data.map((d) => yFormat(d.y).length));
  const labelled = valueLabels(data, step, undefined, longest);
  const byX = new Map(data.map((d) => [d.x, d]));
  const rows: Datum[] = data.map((d, i) => ({
    ...d,
    before: previous?.[i]?.y,
  }));

  const beforeLabel = (i: number) => {
    const p = previous?.[i];
    if (!p) return "";
    const bucket = formatBucketLong(p.date, data[i]!.precision);
    return p.partialFrom
      ? t("series.previousFrom", {
          bucket,
          date: DateFormatter.dayMonth(p.partialFrom),
        })
      : bucket;
  };

  const renderTooltip = ({ active, payload }: TooltipContentProps) => {
    const p = payload?.[0]?.payload as Datum | undefined;
    if (!active || !p) return null;
    const i = data.findIndex((d) => d.x === p.x);
    const before = previous?.[i];
    return (
      <TooltipBox
        title={formatBucketLong(p.date, p.precision)}
        rows={[
          {
            color: points ? colors.bar : colors.barHi,
            value: valueFormat(p.y),
            label: valueLabel,
          },
          ...(before
            ? [
                {
                  mark: marked ? ("mark" as const) : ("ghost" as const),
                  value: valueFormat(before.y),
                  label: beforeLabel(i),
                },
              ]
            : []),
        ]}
        footer={
          !points && p.x === current ? t("series.stillFilling") : undefined
        }
      />
    );
  };

  const xAxis = (
    <XAxis
      dataKey="x"
      {...ax}
      ticks={axisTicks(data)}
      interval="preserveStart"
      minTickGap={4}
      tickFormatter={(x: number) => {
        const p = byX.get(x);
        return p ? axisLabel(p, data) : "";
      }}
    />
  );
  const yAxis = (
    <YAxis
      {...ax}
      axisLine={false}
      hide={hideYAxis}
      width={Y_WIDTH}
      tickFormatter={yFormat}
      // Without an axis there is no round number to end on.
      domain={hideYAxis ? [0, "dataMax"] : domain}
      allowDecimals={false}
    />
  );
  const tooltip = (
    <Tooltip
      content={renderTooltip}
      cursor={points ? { stroke: colors.axis, strokeWidth: 1 } : false}
      isAnimationActive={false}
    />
  );
  const margin = { top: 22, right: 4, bottom: 0, left: 0 };
  const big = hideYAxis && step >= 40;

  return (
    <ResponsiveContainer
      width="100%"
      height="100%"
      onResize={(w) => setWidth(w)}
    >
      {points ? (
        <LineChart data={data} margin={margin} accessibilityLayer>
          <CartesianGrid vertical={false} stroke={colors.grid} />
          {xAxis}
          {yAxis}
          {tooltip}
          <Line
            dataKey="y"
            stroke="none"
            dot={{ r: 3.5, fill: colors.bar, strokeWidth: 0 }}
            activeDot={{ r: 5, fill: colors.signal, strokeWidth: 0 }}
            isAnimationActive={false}
          />
        </LineChart>
      ) : (
        <BarChart
          data={rows}
          margin={margin}
          // The mark lies across this column: both take the same place.
          barGap={pair ? pair.gap : -barWidth}
          accessibilityLayer
        >
          <TideScale id={gradient} />
          {!hideYAxis && (
            <CartesianGrid vertical={false} stroke={colors.grid} />
          )}
          {xAxis}
          {yAxis}
          {tooltip}
          {compared && (
            <Bar
              dataKey="before"
              // Columns are at 300; the mark has to lie on top of them.
              zIndex={marked ? 310 : 300}
              barSize={barWidth}
              isAnimationActive={false}
              shape={(box: Box) =>
                marked ? (
                  <PreviousMark box={box} at={box.payload?.x} />
                ) : (
                  <Column
                    box={box}
                    at={box.payload?.x}
                    fill={colors.ghost}
                    outline={colors.axis}
                    series="previous"
                  />
                )
              }
            />
          )}
          <Bar
            // Recharts places bars in the order they appear: mounted anew with
            // the period before, this one stays on its right.
            key={compared ? "beside" : "alone"}
            dataKey="y"
            barSize={barWidth}
            isAnimationActive={false}
            shape={(box: Box) => (
              <Column
                box={box}
                at={box.payload?.x}
                fill={`url(#${gradient})`}
                open={box.payload?.x === current}
                signal={colors.signal}
                series="current"
              />
            )}
          >
            <LabelList
              dataKey="y"
              content={({ x, y, width: w, height: h, value, index }) => {
                const d = index === undefined ? undefined : rows[index];
                if (!d || !labelled.has(d.x)) return null;
                const label = yFormat(Number(value));
                // The first and last number stay inside the chart.
                const half = label.length * (big ? 4.5 : 4) + 1;
                let middle = Number(x) + Number(w) / 2;
                // A number wider than its column moves right of the period
                // before, when that column reaches up to it.
                const beforeTop =
                  Number(y) + Number(h) * (1 - (d.before ?? 0) / Number(value));
                if (pair && beforeTop < Number(y) - 4)
                  middle = Math.max(middle, Number(x) - pair.gap + half);
                // In the narrow layout the mark would strike a number through.
                const struck =
                  marked && beforeTop < Number(y) && beforeTop > Number(y) - 24;
                return (
                  // Above its own column, with a halo where the average line
                  // passes.
                  <text
                    x={Math.max(half, Math.min(width - half, middle))}
                    y={(struck ? beforeTop : Number(y)) - 7}
                    textAnchor="middle"
                    fill={colors.text}
                    stroke={colors.surface}
                    strokeWidth={4}
                    paintOrder="stroke"
                    fontSize={big ? 15 : 13}
                    fontWeight={700}
                  >
                    {label}
                  </text>
                );
              }}
            />
          </Bar>
          {average != null && (
            <ReferenceLine
              y={average}
              stroke={colors.muted}
              strokeWidth={1.5}
              strokeDasharray="6 4"
            />
          )}
        </BarChart>
      )}
    </ResponsiveContainer>
  );
}
