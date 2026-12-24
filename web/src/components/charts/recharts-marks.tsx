/** Marks shared by the Recharts column charts. */
import {
  useActiveTooltipLabel,
  useIsTooltipActive,
  usePlotArea,
} from "recharts";
import { useChartColors } from "./chart-kit";
import { DIMMED, columnPath } from "./marks";

/** The geometry Recharts hands to a custom bar. */
export interface BarBox {
  x?: number;
  y?: number;
  width?: number;
  height?: number;
}

/** Colour by height: one gradient over the whole plot, not one per column. */
export function TideScale({ id }: { id: string }) {
  const colors = useChartColors();
  const plot = usePlotArea();
  if (!plot) return null;
  return (
    <defs>
      <linearGradient
        id={id}
        gradientUnits="userSpaceOnUse"
        x1="0"
        x2="0"
        y1={plot.y + plot.height}
        y2={plot.y}
      >
        <stop offset="0" stopColor={colors.barLo} />
        <stop offset="1" stopColor={colors.barHi} />
      </linearGradient>
    </defs>
  );
}

const OUTLINE = 1.5;

/** Whether another bucket than this one is hovered. */
function useDimmed(at?: number, named?: string): boolean {
  const hovered = useActiveTooltipLabel();
  const active = useIsTooltipActive();
  return (
    active &&
    hovered !== undefined &&
    (named === undefined ? Number(hovered) !== at : String(hovered) !== named)
  );
}

/**
 * The height of the period before, across the column of this one, where two
 * columns do not fit side by side.
 */
export function PreviousMark({ box, at }: { box: BarBox; at?: number }) {
  const colors = useChartColors();
  const dim = useDimmed(at);
  const { x = 0, y = 0, width = 0, height = 0 } = box;
  if (width <= 0 || height <= 0) return null;
  const left = x - 1;
  const right = x + width + 1;
  return (
    <g className="chart-mark chart-mark-previous" opacity={dim ? DIMMED : 1}>
      {/* A halo, so that the line reads on the column too. */}
      <path
        d={`M${left} ${y}H${right}`}
        stroke={colors.surface}
        strokeWidth={4}
      />
      <line
        x1={left}
        x2={right}
        y1={y}
        y2={y}
        stroke={colors.text}
        strokeWidth={2}
      />
    </g>
  );
}

/** One column: rounded data end, steps back beside the hovered one. */
export function Column({
  box,
  at,
  label: named,
  fill,
  shift = 0,
  open,
  signal,
  radius = 6,
  stroke,
  outline,
  series,
}: {
  box: BarBox;
  /** Value of the x axis this column stands on. */
  at?: number;
  /** The same for a category axis (dates as text). */
  label?: string;
  fill: string;
  shift?: number;
  /** The running bucket: a light fill with an outline. */
  open?: boolean;
  signal?: string;
  /** Rounding of the data end; 0 for a segment below another. */
  radius?: number;
  /** The background colour: separates stacked segments. */
  stroke?: string;
  /** A border drawn inside the column: the period before. */
  outline?: string;
  /** Which of two compared series this column belongs to. */
  series?: "current" | "previous";
}) {
  const dim = useDimmed(at, named);
  const { x = 0, y = 0, width = 0, height = 0 } = box;
  if (width <= 0 || height <= 0) return null;
  const left = x + shift;
  const inset = outline ? OUTLINE / 2 : 0;
  return (
    <g
      className={series ? `chart-mark chart-mark-${series}` : "chart-mark"}
      opacity={dim ? DIMMED : 1}
    >
      <path
        d={columnPath(
          left + inset,
          y + inset,
          width - 2 * inset,
          y + height,
          radius,
        )}
        fill={fill}
        stroke={outline ?? stroke}
        strokeWidth={outline ? OUTLINE : stroke ? 2 : undefined}
        fillOpacity={open ? 0.32 : 1}
      />
      {open && width > 2 && (
        <path
          d={columnPath(left + 1, y + 1, width - 2, y + height, 5)}
          fill="none"
          stroke={signal}
          strokeWidth={2}
        />
      )}
    </g>
  );
}
