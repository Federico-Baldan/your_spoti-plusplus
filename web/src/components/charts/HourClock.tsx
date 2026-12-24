import { useId, type ReactNode } from "react";
import { arcTo, DIMMED, hourAngle, polar, ringSegment } from "./marks";
import { ChartTip } from "./ChartTip";
import { useMarks } from "./use-marks";

export interface DialDatum {
  hour: number;
  /** Share in percent (0–100). */
  value: number;
}

interface Props<T extends DialDatum> {
  data: T[];
  /** Name of the whole drawing. */
  label: string;
  /** "busiest hour". */
  centre: string;
  hourLabel: (hour: number) => string;
  shareLabel: (value: number) => string;
  renderTooltip: (d: T) => ReactNode;
}

const SIZE = 340;
const C = SIZE / 2;
const INNER = SIZE * 0.215;
const OUTER = SIZE * 0.4;

const wedge = (a: number, b: number, inner: number, outer: number) =>
  ringSegment(C, a, b, inner, outer);

/**
 * 24 hours as a dial, midnight on top: the longer the wedge, the bigger the
 * share of that hour. The outer band marks the night, 22 to 6.
 */
export function HourClock<T extends DialDatum>({
  data,
  label,
  centre,
  hourLabel,
  shareLabel,
  renderTooltip,
}: Props<T>) {
  const id = `dial-${useId().replace(/[^\w-]/g, "")}`;
  const max = Math.max(...data.map((d) => d.value), 0) || 1;
  const peak = data.reduce((a, b) => (b.value > a.value ? b : a), data[0]!);
  const { root, active, mark } = useMarks(
    1,
    data.length,
    { row: 0, col: peak.hour },
    true,
  );
  return (
    <div ref={root} className="relative mx-auto h-full max-w-[340px]">
      <svg
        viewBox={`0 0 ${SIZE} ${SIZE}`}
        className="h-full w-full"
        role="group"
        aria-label={label}
      >
        <defs>
          <radialGradient
            id={id}
            gradientUnits="userSpaceOnUse"
            cx={C}
            cy={C}
            r={OUTER}
          >
            <stop offset={INNER / OUTER} stopColor="var(--bar-lo)" />
            <stop offset="1" stopColor="var(--bar-hi)" />
          </radialGradient>
        </defs>
        <path
          d={`M${polar(C, hourAngle(22), OUTER + 5)}${arcTo(C, OUTER + 5, hourAngle(30), 1)}`}
          fill="none"
          stroke="var(--ghost)"
          strokeWidth={3}
          strokeLinecap="round"
        />
        {[INNER - 4, OUTER].map((r) => (
          <circle
            key={r}
            cx={C}
            cy={C}
            r={r}
            fill="none"
            stroke="var(--grid)"
          />
        ))}
        {data.map((d) => (
          <path
            key={d.hour}
            className="chart-mark"
            d={wedge(
              d.hour + 0.08,
              d.hour + 0.92,
              INNER,
              INNER + Math.max(0.03, d.value / max) * (OUTER - INNER),
            )}
            fill={d === peak ? "var(--foreground)" : `url(#${id})`}
            opacity={active && active.col !== d.hour ? DIMMED : 1}
          />
        ))}
        {[0, 6, 12, 18].map((h) => (
          <text
            key={h}
            x={C + Math.cos(hourAngle(h)) * (OUTER + 19)}
            y={C + Math.sin(hourAngle(h)) * (OUTER + 19)}
            dominantBaseline="central"
            textAnchor="middle"
            fontSize={12}
            fill="var(--muted-foreground)"
          >
            {String(h).padStart(2, "0")}
          </text>
        ))}
        <text
          x={C}
          y={C + 2}
          textAnchor="middle"
          fontSize={24}
          fontWeight={800}
          fill="var(--foreground)"
        >
          {hourLabel(peak.hour)}
        </text>
        <text
          x={C}
          y={C + 21}
          textAnchor="middle"
          fontSize={12}
          fill="var(--muted-foreground)"
        >
          {centre}
        </text>
        {/* The whole radius of an hour answers, not only the wedge. */}
        {data.map((d) => (
          <path
            key={d.hour}
            {...mark(0, d.hour)}
            aria-label={`${hourLabel(d.hour)}: ${shareLabel(d.value)}`}
            d={wedge(d.hour, d.hour + 1, INNER, OUTER + 4)}
            fill="transparent"
            className="focus-visible:stroke-ring outline-none focus-visible:stroke-2"
          />
        ))}
      </svg>
      {active && data[active.col] && (
        <ChartTip x={active.x} y={active.y}>
          {renderTooltip(data[active.col]!)}
        </ChartTip>
      )}
    </div>
  );
}
