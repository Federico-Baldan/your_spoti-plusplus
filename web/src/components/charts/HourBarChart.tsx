import { useId, type ReactNode } from "react";
import {
  Bar,
  BarChart,
  CartesianGrid,
  LabelList,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
  type TooltipContentProps,
} from "recharts";
import { formatPercent } from "@/lib/format";
import { axisProps, useChartColors } from "./chart-kit";
import { Column, TideScale, type BarBox } from "./recharts-marks";

export interface HourDatum {
  hour: number;
  /** Share in percent (0–100). */
  value: number;
}

interface Props<T extends HourDatum> {
  data: T[];
  renderTooltip: (d: T, color: string) => ReactNode;
}

/** 24 columns (hour of day) in the two-stop bar scale, the peak labelled. */
export function HourBarChart<T extends HourDatum>({
  data,
  renderTooltip,
}: Props<T>) {
  const colors = useChartColors();
  const gradient = `hours-${useId().replace(/[^\w-]/g, "")}`;
  const ax = axisProps(colors);
  const peak = data.reduce<T | undefined>(
    (a, b) => (b.value > (a?.value ?? 0) ? b : a),
    undefined,
  );

  const content = ({ active, payload }: TooltipContentProps) => {
    const d = payload?.[0]?.payload as T | undefined;
    if (!active || !d) return null;
    return renderTooltip(d, colors.barHi);
  };

  return (
    <ResponsiveContainer width="100%" height="100%">
      <BarChart
        data={data}
        margin={{ top: 22, right: 8, bottom: 0, left: 0 }}
        barCategoryGap={2}
        accessibilityLayer
      >
        <TideScale id={gradient} />
        <CartesianGrid vertical={false} stroke={colors.grid} />
        <XAxis
          dataKey="hour"
          {...ax}
          ticks={[0, 6, 12, 18]}
          interval={0}
          tickFormatter={(h: number) => String(h).padStart(2, "0")}
        />
        <YAxis
          {...ax}
          axisLine={false}
          width={44}
          tickFormatter={(v: number) => `${v} %`}
          allowDecimals={false}
        />
        <Tooltip content={content} cursor={false} isAnimationActive={false} />
        <Bar
          dataKey="value"
          maxBarSize={24}
          isAnimationActive={false}
          shape={(box: BarBox & { payload?: T }) => (
            <Column
              box={box}
              at={box.payload?.hour}
              fill={`url(#${gradient})`}
            />
          )}
        >
          <LabelList
            dataKey="value"
            content={({ x, y, width, index }) =>
              peak && index !== undefined && data[index] === peak ? (
                <text
                  x={Number(x) + Number(width) / 2}
                  y={Number(y) - 7}
                  textAnchor="middle"
                  fill={colors.text}
                  stroke={colors.surface}
                  strokeWidth={4}
                  paintOrder="stroke"
                  fontSize={13}
                  fontWeight={700}
                >
                  {formatPercent(peak.value, 1)}
                </text>
              ) : null
            }
          />
        </Bar>
      </BarChart>
    </ResponsiveContainer>
  );
}
