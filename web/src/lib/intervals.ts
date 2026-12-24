// Interval presets and URL (de)serialisation. The URL names are English
// ("Today", "This week", …) whatever the language, so shared links work for
// everybody.
import type { Timesplit } from "@/api/types";
import i18n from "@/i18n";
import { addDay, todayIn, zonedMidnight } from "./calendar";
import {
  addDays,
  addMonths,
  getAppropriateTimesplitFromRange,
  getDateZone,
} from "./date";

export interface Interval {
  start: Date;
  end: Date;
  timesplit: Timesplit;
}

export type PresetName = "today" | "week" | "month" | "year";

export type IntervalDetail =
  | { type: "preset"; name: PresetName }
  | { type: "userbased"; name: "all" }
  | { type: "custom"; start: Date; end: Date };

export interface ResolvedInterval {
  detail: IntervalDetail;
  interval: Interval;
}

interface PresetDef {
  name: PresetName | "all";
  urlName: string;
}

/** Order of the interval selector. Labels: presetLabel(name). */
export const INTERVAL_OPTIONS: readonly PresetDef[] = [
  { name: "today", urlName: "Today" },
  { name: "week", urlName: "This week" },
  { name: "month", urlName: "This month" },
  { name: "year", urlName: "This year" },
  { name: "all", urlName: "All" },
];

/** Label of a preset in the UI language ("Heute", "Today", …). */
export function presetLabel(name: PresetName | "all"): string {
  return i18n.t(`common:intervals.${name}`);
}

export const DEFAULT_DETAIL: IntervalDetail = { type: "preset", name: "today" };

export function detailFromName(name: PresetName | "all"): IntervalDetail {
  return name === "all"
    ? { type: "userbased", name: "all" }
    : { type: "preset", name };
}

export function detailKey(detail: IntervalDetail): string {
  return detail.type === "custom" ? "custom" : detail.name;
}

export function detailLabel(detail: IntervalDetail): string {
  if (detail.type === "custom") return i18n.t("common:intervals.custom");
  return presetLabel(detail.name);
}

/**
 * Start of the day, week, month or year of "now" in the statistics' time zone,
 * moved by "back" periods.
 */
function periodStart(
  period: PresetName,
  now: Date,
  back = 0,
  zone = getDateZone(),
): Date {
  let day = todayIn(zone, now);
  if (period === "today") day = addDay(day, -back);
  if (period === "week") {
    const sinceMonday = (new Date(`${day}T00:00:00Z`).getUTCDay() + 6) % 7;
    day = addDay(day, -sinceMonday - 7 * back);
  }
  if (period === "month" || period === "year") {
    const [y = 0, m = 1] = day.split("-").map(Number);
    const month = period === "year" ? 0 : m - 1 - back;
    const year = period === "year" ? y - back : y;
    day = new Date(Date.UTC(year, month, 1)).toISOString().slice(0, 10);
  }
  return zonedMidnight(day, zone);
}

/** First listen minus one day. */
export function allTimeStart(
  firstListenedAt: string | null | undefined,
  now: Date,
  zone = getDateZone(),
): Date {
  if (firstListenedAt) {
    const d = new Date(firstListenedAt);
    if (!Number.isNaN(d.getTime())) return addDays(d, -1);
  }
  return periodStart("year", now, 0, zone);
}

/**
 * Turns a detail into concrete dates. "now" is fixed at resolve time so that
 * query keys stay stable until the user picks an interval again.
 */
export function resolveInterval(
  detail: IntervalDetail,
  firstListenedAt: string | null | undefined,
  now: Date = new Date(),
  zone = getDateZone(),
): Interval {
  switch (detail.type) {
    case "preset":
      return {
        start: periodStart(detail.name, now, 0, zone),
        end: now,
        timesplit:
          detail.name === "today"
            ? "hour"
            : detail.name === "year"
              ? "month"
              : "day",
      };
    case "userbased": {
      const start = allTimeStart(firstListenedAt, now, zone);
      return {
        start,
        end: now,
        timesplit: getAppropriateTimesplitFromRange(start, now),
      };
    }
    case "custom":
      return {
        start: detail.start,
        end: detail.end,
        timesplit: getAppropriateTimesplitFromRange(detail.start, detail.end),
      };
  }
}

/** URL params for a detail: {gname} or {gtype, gstart, gend}. */
export function detailToQuery(
  detail: IntervalDetail,
  prefix: string,
): Record<string, string> {
  if (detail.type === "custom") {
    return {
      [`${prefix}type`]: "custom",
      [`${prefix}start`]: detail.start.toISOString(),
      [`${prefix}end`]: detail.end.toISOString(),
    };
  }
  const def = INTERVAL_OPTIONS.find((o) => o.name === detail.name);
  return { [`${prefix}name`]: def?.urlName ?? "Today" };
}

/** Reads a detail from URL params. Unknown or missing → null. */
export function queryToDetail(
  params: URLSearchParams,
  prefix: string,
): IntervalDetail | null {
  const type = params.get(`${prefix}type`);
  const start = params.get(`${prefix}start`);
  const end = params.get(`${prefix}end`);
  const name = params.get(`${prefix}name`);
  if (type === "custom" && start && end) {
    const s = new Date(start);
    const e = new Date(end);
    // false too when one of the two is no date
    if (s.getTime() < e.getTime()) return { type: "custom", start: s, end: e };
    return null;
  }
  if (name) {
    const def = INTERVAL_OPTIONS.find((o) => o.urlName === name);
    if (def) return detailFromName(def.name);
  }
  return null;
}

/** Removes the interval params (and nothing else) from a URLSearchParams copy. */
export function stripIntervalParams(
  params: URLSearchParams,
  prefix: string,
): URLSearchParams {
  const copy = new URLSearchParams(params);
  for (const k of ["type", "start", "end", "name"])
    copy.delete(`${prefix}${k}`);
  return copy;
}

/** Same-length period right before [start, end]. */
export function getLastPeriod(
  start: Date,
  end: Date,
): { start: Date; end: Date } {
  const diff = end.getTime() - start.getTime();
  return {
    start: new Date(start.getTime() - diff),
    end: new Date(end.getTime() - diff),
  };
}

/** Presets of the custom range dialog. */
export function customRangePresets(
  now = new Date(),
): { label: string; start: Date; end: Date }[] {
  const day = 24 * 60 * 60 * 1000;
  const yesterday = periodStart("today", now, 1);
  const lastWeekStart = periodStart("week", now, 1);
  const lastMonthStart = periodStart("month", now, 1);
  const lastYearStart = periodStart("year", now, 1);
  const endOf = (d: Date) => new Date(d.getTime() - 1);
  const minusDays = (n: number) => {
    const d = new Date(now);
    d.setDate(d.getDate() - n);
    return d;
  };
  const label = (key: string) => i18n.t(`common:intervals.presets.${key}`);
  return [
    {
      label: label("yesterday"),
      start: yesterday,
      end: endOf(periodStart("today", now)),
    },
    {
      label: label("lastWeek"),
      start: lastWeekStart,
      end: endOf(periodStart("week", now)),
    },
    {
      label: label("lastMonth"),
      start: lastMonthStart,
      end: endOf(periodStart("month", now)),
    },
    {
      label: label("lastYear"),
      start: lastYearStart,
      end: endOf(periodStart("year", now)),
    },
    {
      label: label("last24Hours"),
      start: new Date(now.getTime() - day),
      end: now,
    },
    {
      label: label("last7Days"),
      start: new Date(now.getTime() - 7 * day),
      end: now,
    },
    { label: label("last30Days"), start: minusDays(30), end: now },
    { label: label("last3Months"), start: addMonths(now, -3), end: now },
    { label: label("last12Months"), start: addMonths(now, -12), end: now },
    { label: label("last2Years"), start: addMonths(now, -24), end: now },
    { label: label("last10Years"), start: addMonths(now, -120), end: now },
  ];
}

/** Stable string for query keys. */
export function intervalKey(interval: Pick<Interval, "start" | "end">): string {
  return `${interval.start.getTime()}-${interval.end.getTime()}`;
}
