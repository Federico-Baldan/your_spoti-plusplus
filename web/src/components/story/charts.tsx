// The drawings of the story: plain SVG in the ink of the slide (CSS
// variables). Pictures, not controls: no tab stops, no hover.
import { useEffect, useRef, useState, type ReactNode } from "react";
import {
  arcTo,
  columnPath,
  hourAngle,
  polar,
  ringSegment,
} from "@/components/charts/marks";

/** Draws at the size the slide leaves, so text keeps its size. */
function Drawing({
  label,
  children,
}: {
  label: string;
  children: (width: number, height: number) => ReactNode;
}) {
  const ref = useRef<HTMLDivElement>(null);
  const [size, setSize] = useState({ width: 320, height: 240 });
  useEffect(() => {
    const el = ref.current;
    if (!el || typeof ResizeObserver === "undefined") return;
    const observer = new ResizeObserver(([entry]) => {
      const { width, height } = entry!.contentRect;
      if (width > 0 && height > 0) setSize({ width, height });
    });
    observer.observe(el);
    return () => observer.disconnect();
  }, []);
  return (
    <div ref={ref} className="story-draw">
      <svg
        viewBox={`0 0 ${size.width} ${size.height}`}
        role="img"
        aria-label={label}
      >
        {children(size.width, size.height)}
      </svg>
    </div>
  );
}

const grow = (n: number) => ({
  className: "grow",
  style: { "--n": n } as React.CSSProperties,
});

/** Columns over time, one of them in the accent with its figure. */
export function StoryColumns({
  values,
  hot,
  ticks,
  hotText,
  label,
}: {
  values: number[];
  hot: number;
  /** Axis text by column index. */
  ticks: Map<number, string>;
  hotText: string;
  label: string;
}) {
  return (
    <Drawing label={label}>
      {(w, h) => {
        const step = w / values.length;
        const width = Math.min(34, step * 0.66);
        const base = h - 26;
        const max = Math.max(...values, 1);
        const top = (v: number) => base - (v / max) * (base - 28);
        const centre = (i: number) => i * step + step / 2;
        // Keeps a label at either end inside the drawing.
        const within = (x: number, half: number) =>
          Math.max(half, Math.min(w - half, x));
        return (
          <>
            {values.map((v, i) =>
              v > 0 ? (
                <path
                  key={i}
                  d={columnPath(centre(i) - width / 2, top(v), width, base)}
                  fill={i === hot ? "var(--hot)" : "var(--mark)"}
                  {...grow(i)}
                />
              ) : null,
            )}
            <line className="story-base" x1={0} x2={w} y1={base} y2={base} />
            <text
              className="story-value"
              textAnchor="middle"
              x={within(centre(hot), hotText.length * 5.2)}
              y={top(values[hot] ?? 0) - 8}
            >
              {hotText}
            </text>
            {[...ticks].map(([i, text]) => (
              <text
                key={i}
                className="story-axis"
                textAnchor="middle"
                x={within(centre(i), text.length * 4)}
                y={h - 6}
              >
                {text}
              </text>
            ))}
          </>
        );
      }}
    </Drawing>
  );
}

/** Every day as a spoke; the longest streak is marked inside the circle. */
export function StreakDisc({
  days,
  centre,
  label,
}: {
  days: { plays: number; streak: boolean }[];
  centre: string;
  label: string;
}) {
  return (
    <Drawing label={label}>
      {(w, h) => {
        const size = Math.min(w, h);
        const c = size / 2;
        const inner = size * 0.23;
        const outer = size * 0.47;
        const max = Math.max(...days.map((d) => d.plays), 1);
        const angle = (i: number) =>
          (i / days.length) * 2 * Math.PI - Math.PI / 2;
        const line = (i: number, from: number, to: number) =>
          `M${polar(c, angle(i), from)}L${polar(c, angle(i), to)}`;
        const spoke = Math.max(
          1.2,
          Math.min(6, ((2 * Math.PI * inner) / days.length) * 0.7),
        );
        return (
          <g transform={`translate(${(w - size) / 2} ${(h - size) / 2})`}>
            {[0.5, 1].map((k) => (
              <circle
                key={k}
                cx={c}
                cy={c}
                r={inner + (outer - inner) * k}
                fill="none"
                stroke="var(--grid)"
              />
            ))}
            {days.map((d, i) => (
              <g key={i}>
                {d.plays > 0 && (
                  <path
                    d={line(
                      i,
                      inner,
                      inner + (d.plays / max) * (outer - inner),
                    )}
                    stroke={d.streak ? "var(--hot)" : "var(--mark)"}
                    strokeWidth={spoke}
                    strokeLinecap="round"
                  />
                )}
                {d.streak && (
                  <path
                    d={line(i, inner - 9, inner - 4)}
                    stroke="var(--hot)"
                    strokeWidth={spoke * 1.6}
                  />
                )}
              </g>
            ))}
            <text
              className="story-big"
              textAnchor="middle"
              x={c}
              y={c + size * 0.04}
              fontSize={size * 0.12}
            >
              {centre}
            </text>
          </g>
        );
      }}
    </Drawing>
  );
}

/** 24 hours, midnight on top; the busiest one in the accent. */
export function StoryDial({
  shares,
  label,
}: {
  /** One value per hour. */
  shares: number[];
  label: string;
}) {
  return (
    <Drawing label={label}>
      {(w, h) => {
        const size = Math.min(w, h);
        const c = size / 2;
        const inner = size * 0.2;
        const outer = size / 2 - 26;
        const max = Math.max(...shares, 1e-9);
        const peak = shares.indexOf(Math.max(...shares));
        return (
          <g transform={`translate(${(w - size) / 2} ${(h - size) / 2})`}>
            <path
              d={`M${polar(c, hourAngle(22), outer + 5)}${arcTo(c, outer + 5, hourAngle(30), 1)}`}
              fill="none"
              stroke="var(--ghost)"
              strokeWidth={3}
              strokeLinecap="round"
            />
            {[inner - 4, outer].map((r) => (
              <circle
                key={r}
                cx={c}
                cy={c}
                r={r}
                fill="none"
                stroke="var(--grid)"
              />
            ))}
            {shares.map((v, i) => (
              <path
                key={i}
                d={ringSegment(
                  c,
                  i + 0.08,
                  i + 0.92,
                  inner,
                  inner + Math.max(0.03, v / max) * (outer - inner),
                )}
                fill={i === peak ? "var(--hot)" : "var(--mark)"}
              />
            ))}
            {[0, 6, 12, 18].map((hour) => (
              <text
                key={hour}
                className="story-axis"
                textAnchor="middle"
                x={c + Math.cos(hourAngle(hour)) * (outer + 17)}
                y={c + Math.sin(hourAngle(hour)) * (outer + 17) + 4}
              >
                {String(hour).padStart(2, "0")}
              </text>
            ))}
          </g>
        );
      }}
    </Drawing>
  );
}

/** One block on a line of clock hours. */
export function SessionLine({
  start,
  end,
  format,
  label,
}: {
  start: number;
  end: number;
  format: (ms: number) => string;
  label: string;
}) {
  const HOUR = 3_600_000;
  const from = (Math.floor(start / HOUR) - 1) * HOUR;
  const to = (Math.ceil(end / HOUR) + 1) * HOUR;
  return (
    <Drawing label={label}>
      {(w, h) => {
        const x = (ms: number) => ((ms - from) / (to - from)) * w;
        const bar = Math.max(56, Math.min(150, h * 0.3));
        const y = h / 2 - bar / 2 - 10;
        const hours = Math.round((to - from) / HOUR);
        // "07:00 PM" needs more room than "19:00"; the labels at the ends
        // grow inwards, hence one and a half widths.
        const room = format(from).length * 10.5 + 8;
        const every = Math.max(1, Math.ceil((room * hours) / w));
        const ticks = Array.from(
          { length: Math.floor(hours / every) + 1 },
          (_, i) => from + i * every * HOUR,
        );
        return (
          <>
            <rect
              y={y}
              width={w}
              height={bar}
              rx={6}
              fill="var(--sink)"
              fillOpacity={0.14}
            />
            <rect
              x={x(start)}
              y={y}
              width={Math.max(4, x(end) - x(start))}
              height={bar}
              rx={6}
              fill="var(--hot)"
              {...grow(0)}
            />
            {ticks.map((t, i) => (
              <g key={t}>
                <line
                  className="story-base"
                  x1={x(t)}
                  x2={x(t)}
                  y1={y + bar + 6}
                  y2={y + bar + 14}
                />
                <text
                  className="story-axis"
                  x={x(t)}
                  y={y + bar + 32}
                  textAnchor={
                    i === 0 ? "start" : x(t) > w - 24 ? "end" : "middle"
                  }
                >
                  {format(t)}
                </text>
              </g>
            ))}
            <text className="story-value" x={x(start)} y={y - 10}>
              {format(start)}
            </text>
            <text
              className="story-value"
              x={x(end)}
              y={y + bar + 54}
              textAnchor="end"
            >
              {format(end)}
            </text>
          </>
        );
      }}
    </Drawing>
  );
}

/** Where a year lies between 1960 (or earlier) and now. */
export function YearRuler({
  year,
  from,
  to,
  label,
}: {
  year: number;
  from: number;
  to: number;
  label: string;
}) {
  return (
    <Drawing label={label}>
      {(w, h) => {
        const x = (y: number) => 14 + ((y - from) / (to - from)) * (w - 28);
        const mid = h / 2 + Math.min(80, h * 0.18);
        const k = Math.max(1, Math.min(2.4, h / 220));
        const years = Array.from({ length: to - from + 1 }, (_, i) => from + i);
        return (
          <>
            {years.map((y) => (
              <line
                key={y}
                x1={x(y)}
                x2={x(y)}
                y1={mid}
                y2={mid - k * (y % 10 === 0 ? 28 : 12)}
                stroke="var(--sink)"
                strokeOpacity={y % 10 === 0 ? 0.8 : 0.35}
                strokeWidth={2}
              />
            ))}
            {years
              .filter((y) => y % 20 === 0)
              .map((y) => (
                <text
                  key={y}
                  className="story-axis"
                  textAnchor="middle"
                  x={x(y)}
                  y={mid + 22}
                >
                  {y}
                </text>
              ))}
            <line
              x1={x(year)}
              x2={x(year)}
              y1={mid}
              y2={mid - 90 * k}
              stroke="var(--hot)"
              strokeWidth={6}
              strokeLinecap="round"
              {...grow(0)}
            />
            <text
              className="story-value"
              textAnchor="middle"
              x={Math.max(20, Math.min(w - 20, x(year)))}
              y={mid - 90 * k - 12}
            >
              {year}
            </text>
          </>
        );
      }}
    </Drawing>
  );
}
