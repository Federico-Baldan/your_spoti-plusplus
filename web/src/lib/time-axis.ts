// What a time chart prints: axis labels, values on columns, the running bucket.
import type { DateId } from "@/api/types";
import { DateFormatter, getDateZone, wallClock } from "./date";
import {
  buildXYData,
  formatBucketShort,
  getDateFromIndex,
  type SeriesPoint,
} from "./stats";

/** Bucket indexes that get an axis label. */
export function axisTicks(points: SeriesPoint[]): number[] {
  const n = points.length;
  if (n === 0) return [];
  const precision = points[0]!.precision;
  const pick = (test: (p: SeriesPoint) => boolean) =>
    points.filter(test).map((p) => p.x);
  if (precision === "hour")
    return n <= 25
      ? pick((p) => p.date.getHours() % 6 === 0)
      : pick((p) => p.date.getHours() === 0).filter(
          (_, i, all) => i % Math.ceil(all.length / 6) === 0,
        );
  if (precision === "day" || precision === "week") {
    if (n <= 7) return pick(() => true);
    if (n <= 31)
      return pick((p) => [1, 8, 15, 22, 29].includes(p.date.getDate()));
  }
  if (precision === "month") {
    if (n <= 12) return pick(() => true);
    const januaries = pick((p) => p.date.getMonth() === 0);
    if (januaries.length > 1)
      return januaries.filter(
        (_, i) => i % Math.ceil(januaries.length / 8) === 0,
      );
  }
  if (precision === "year" && n <= 8) return pick(() => true);
  return [...new Set([0, Math.floor((n - 1) / 2), n - 1])].map(
    (i) => points[i]!.x,
  );
}

export function axisLabel(point: SeriesPoint, points: SeriesPoint[]): string {
  const { date, precision } = point;
  const n = points.length;
  if (precision === "hour" && n <= 25)
    return String(date.getHours()).padStart(2, "0");
  if (precision === "day" || precision === "week") {
    if (n <= 7) return DateFormatter.weekdayShort(date);
    if (n <= 31) return String(date.getDate());
  }
  if (precision === "month" && n > 12 && date.getMonth() === 0)
    return DateFormatter.year(date);
  return formatBucketShort(date, precision);
}

/**
 * "now" on the calendar of the buckets. Buckets are built in browser time from
 * the server's calendar fields, so that is the statistics time zone.
 */
function calendarNow(now: Date): Date {
  const zone = getDateZone();
  return zone ? new Date(now.toLocaleString("en-US", { timeZone: zone })) : now;
}

/** Index of the bucket that contains `now`, or -1. */
export function currentBucket(points: SeriesPoint[], now = new Date()): number {
  const local = calendarNow(now);
  const found = points.find((p) => {
    const next = getDateFromIndex(1, p.date, p.precision);
    return p.date <= local && local < next;
  });
  return found ? found.x : -1;
}

/** A value beside each column below this width would run into its neighbour. */
const LABELLED_SLOT = 30;
/** Width of one character of a value label (13px, bold). */
const LABEL_CHAR = 7.5;

/**
 * Which columns carry their value: all of them once each has room for the
 * longest one (30px at least), otherwise the peak (and the running bucket,
 * except over all time).
 */
export function valueLabels(
  points: (SeriesPoint & { y: number })[],
  columnWidth: number,
  now = new Date(),
  labelChars = 0,
): Set<number> {
  const n = points.length;
  if (n === 0) return new Set();
  const precision = points[0]!.precision;
  if (columnWidth >= Math.max(LABELLED_SLOT, labelChars * LABEL_CHAR + 4))
    return new Set(points.filter((p) => p.y > 0).map((p) => p.x));
  const peak = points.reduce((a, b) => (b.y > a.y ? b : a));
  const picked = new Set<number>(peak.y > 0 ? [peak.x] : []);
  const long = precision === "year" || (precision === "month" && n > 12);
  const current = currentBucket(points, now);
  // Not right beside the peak: the two numbers would overlap.
  if (!long && current >= 0 && Math.abs(current - peak.x) > 1) {
    if (points.find((p) => p.x === current)!.y > 0) picked.add(current);
  }
  return picked;
}

/**
 * Average of the buckets that are over (the running and future ones would drag
 * it down). Null when there is nothing to draw a line for.
 */
export function averageOf(
  points: (SeriesPoint & { y: number })[],
  now = new Date(),
): number | null {
  const local = calendarNow(now);
  const done = points.filter(
    (p) => getDateFromIndex(1, p.date, p.precision) <= local,
  );
  const used = done.length > 0 ? done : points;
  const sum = used.reduce((a, p) => a + p.y, 0);
  return sum > 0 ? sum / used.length : null;
}

/** A bucket of the period before, drawn beside one of this period. */
export interface PreviousColumn {
  date: Date;
  y: number;
  /** Set when the period before starts inside this month or year. */
  partialFrom?: Date;
}

/**
 * The buckets of the period before, by position: the first beside the first.
 * Empty when that period had no plays.
 */
export function previousColumns(
  current: SeriesPoint[],
  rows: { _id: DateId | null; value: number }[],
  start: Date,
  end: Date,
): (PreviousColumn | undefined)[] {
  const before = buildXYData(rows, start, end);
  if (!before.some((p) => p.y > 0)) return [];
  const wall = new Date(wallClock(start));
  const from = new Date(
    wall.getUTCFullYear(),
    wall.getUTCMonth(),
    wall.getUTCDate(),
  );
  return current.map((_, i) => {
    const p = before[i];
    if (!p) return undefined;
    const long = p.precision === "month" || p.precision === "year";
    const partial = i === 0 && long && from > p.date;
    return { date: p.date, y: p.y, ...(partial && { partialFrom: from }) };
  });
}
