/** Shapes shared by the hand drawn and the Recharts marks. */

/** A column with a rounded data end that stands square on its baseline. */
export function columnPath(
  x: number,
  y: number,
  width: number,
  base: number,
  radius = 6,
): string {
  const r = Math.max(0, Math.min(radius, width / 2, base - y));
  return `M${x} ${base}V${y + r}q0 ${-r} ${r} ${-r}h${width - 2 * r}q${r} 0 ${r} ${r}V${base}z`;
}

/** Opacity of the marks beside the hovered one. */
export const DIMMED = 0.42;

/** Angle of an hour on a 24 hour dial, midnight on top. */
export const hourAngle = (hour: number) =>
  (hour / 24) * 2 * Math.PI - Math.PI / 2;

/** "x y" of a point around (c, c). */
export const polar = (c: number, angle: number, r: number) =>
  `${(c + Math.cos(angle) * r).toFixed(2)} ${(c + Math.sin(angle) * r).toFixed(2)}`;

export const arcTo = (c: number, r: number, angle: number, sweep: 0 | 1) =>
  `A${r} ${r} 0 0 ${sweep} ${polar(c, angle, r)}`;

/** A ring segment from hour a to hour b, between two radii. */
export const ringSegment = (
  c: number,
  a: number,
  b: number,
  inner: number,
  outer: number,
) =>
  `M${polar(c, hourAngle(a), inner)}L${polar(c, hourAngle(a), outer)}${arcTo(c, outer, hourAngle(b), 1)}L${polar(c, hourAngle(b), inner)}${arcTo(c, inner, hourAngle(a), 0)}z`;
