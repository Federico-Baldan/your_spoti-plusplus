// Chart data helpers.
import type { DateId } from "@/api/types";
import { DateFormatter, wallClock } from "./date";

export type Precision = "hour" | "day" | "week" | "month" | "year";

/** Cuts minutes/seconds (and hours with eraseHour). */
export function fresh(d: Date, eraseHour = false): Date {
  const date = new Date(d.getTime());
  date.setMilliseconds(0);
  date.setSeconds(0);
  date.setMinutes(0);
  if (eraseHour) date.setHours(0);
  return date;
}

export function buildFromDateId(id: DateId): Date {
  return fresh(
    new Date(id.year, (id.month ?? 1) - 1, id.day ?? 1, id.hour ?? 0),
  );
}

export function getPrecisionFromDateId(id: DateId): Precision {
  if ("hour" in id && id.hour !== undefined) return "hour";
  if ("day" in id && id.day !== undefined) return "day";
  if ("month" in id && id.month !== undefined) return "month";
  return "year";
}

export function getDateFromIndex(
  index: number,
  start: Date,
  precision: Precision,
): Date {
  const date = fresh(start, precision !== "hour");
  switch (precision) {
    case "year":
      date.setFullYear(date.getFullYear() + index);
      break;
    case "month":
      date.setMonth(date.getMonth() + index);
      break;
    case "week":
      date.setDate(date.getDate() + index * 7);
      break;
    case "day":
      date.setDate(date.getDate() + index);
      break;
    case "hour":
      date.setHours(date.getHours() + index);
      break;
  }
  return date;
}

export interface SeriesPoint {
  /** Bucket index from the start of the interval. */
  x: number;
  date: Date;
  precision: Precision;
}

const HOUR_MS = 60 * 60 * 1000;

/** The bucket a wall clock time (wallClock) falls into. */
function bucketOf(wall: number, precision: Precision): number {
  const d = new Date(wall);
  if (precision !== "hour") d.setUTCHours(0);
  if (precision === "year") d.setUTCMonth(0, 1);
  else if (precision === "month") d.setUTCDate(1);
  return d.getTime();
}

/** All buckets from start to end, as wall clock times of the statistics. */
function bucketAxis(start: Date, end: Date, precision: Precision): number[] {
  const last = bucketOf(wallClock(end), precision);
  const axis: number[] = [];
  if (precision === "hour") {
    // By instants, so that the axis has the hours the zone's clock had.
    for (let t = start.getTime(); axis.length < 100000; t += HOUR_MS) {
      const wall = wallClock(new Date(t));
      if (wall > last || t > end.getTime() + HOUR_MS) break;
      if (axis.length === 0 || wall > axis[axis.length - 1]!) axis.push(wall);
    }
    return axis;
  }
  const d = new Date(bucketOf(wallClock(start), precision));
  while (d.getTime() <= last && axis.length < 100000) {
    axis.push(d.getTime());
    if (precision === "year") d.setUTCFullYear(d.getUTCFullYear() + 1);
    else if (precision === "month") d.setUTCMonth(d.getUTCMonth() + 1);
    else d.setUTCDate(d.getUTCDate() + (precision === "week" ? 7 : 1));
  }
  return axis;
}

/** A wall clock time as a browser Date showing the same, for formatting. */
function shownAs(wall: number): Date {
  const d = new Date(wall);
  return new Date(
    d.getUTCFullYear(),
    d.getUTCMonth(),
    d.getUTCDate(),
    d.getUTCHours(),
  );
}

/**
 * Places grouped rows on a continuous bucket axis from start to end. Rows carry
 * the calendar fields of the statistics' time zone, so the axis is built in
 * that zone too. Missing buckets get the default values (0) unless doNotFill is
 * set. Rows outside [start, end] are dropped.
 */
export function fillBuckets<V extends Record<string, number>>(
  rows: { _id: DateId; values: V }[],
  start: Date,
  end: Date,
  defaults: V,
  doNotFill = false,
): (SeriesPoint & V)[] {
  if (rows.length === 0) return [];
  const precision = getPrecisionFromDateId(rows[0]!._id);
  const axis = bucketAxis(start, end, precision);
  const built: (SeriesPoint & V)[] = [];
  let index = 0;
  const fill = (values: V) => {
    built.push({ ...values, x: index, date: shownAs(axis[index]!), precision });
  };
  for (const row of rows) {
    const { year, month, day, hour } = row._id;
    const wall = Date.UTC(year, (month ?? 1) - 1, day ?? 1, hour ?? 0);
    if (axis.length === 0 || wall < axis[0]!) continue;
    for (; index < axis.length && axis[index]! < wall; index++) {
      if (!doNotFill) fill(defaults);
    }
    if (index >= axis.length) break;
    fill(row.values);
    index++;
  }
  if (!doNotFill) {
    for (; index < axis.length; index++) fill(defaults);
  }
  return built;
}

/** Single value series ({y}) from rows with _id + value. */
export function buildXYData(
  data: { _id: DateId | null; value: number }[],
  start: Date,
  end: Date,
  doNotFill = false,
): (SeriesPoint & { y: number })[] {
  const rows = data.filter(
    (d): d is { _id: DateId; value: number } => d._id != null,
  );
  return fillBuckets(
    rows.map((d) => ({ _id: d._id, values: { y: d.value } })),
    start,
    end,
    { y: 0 },
    doNotFill,
  );
}

/** Short axis label of a bucket. */
export function formatBucketShort(date: Date, precision: Precision): string {
  switch (precision) {
    case "hour":
      return DateFormatter.hour(date);
    case "day":
    case "week":
      return DateFormatter.dayMonth(date);
    case "month":
      return DateFormatter.monthShort(date);
    case "year":
      return DateFormatter.year(date);
  }
}

/** Full tooltip label of a bucket. */
export function formatBucketLong(date: Date, precision: Precision): string {
  switch (precision) {
    case "hour":
      return DateFormatter.hourDayMonthYear(date);
    case "day":
    case "week":
      return DateFormatter.longDate(date);
    case "month":
      return DateFormatter.monthYear(date);
    case "year":
      return DateFormatter.year(date);
  }
}

/** Fractional year (e.g. 2004.5) → "Juli 2004" (average album release date). */
export function formatFractionalYear(value: number): string {
  const year = Math.floor(value);
  const month = Math.min(11, Math.max(0, Math.floor((value - year) * 12)));
  return DateFormatter.monthYear(new Date(year, month, 1));
}

/** Percentage change, rounded down in absolute value. */
export function getPercentMore(old: number, now: number): number {
  if (old === now) return 0;
  if (old === 0) return 100;
  if (now === 0) return -100;
  if (now > old) return Math.floor((now / old - 1) * 100);
  return Math.floor((1 - now / old) * 100) * -1;
}

export const msToMinutes = (ms: number) => Math.floor(ms / 1000 / 60);

/** Share in percent with two decimals, floored. */
export function percentOf(part: number, total: number): number {
  if (!total) return 0;
  return Math.floor((part / total) * 10000) / 100;
}

/** Hours 0–23 from rows with _id = hour; value = share of the total in percent (one decimal, floored). */
export function hourShares<R extends { _id: number; count: number }>(
  rows: R[],
): { hour: number; count: number; value: number }[] {
  const total = rows.reduce((a, r) => a + r.count, 0);
  return Array.from({ length: 24 }, (_, hour) => {
    const r = rows.find((x) => x._id === hour);
    const count = r?.count ?? 0;
    return {
      hour,
      count,
      value: total > 0 ? Math.floor((count / total) * 1000) / 10 : 0,
    };
  });
}
