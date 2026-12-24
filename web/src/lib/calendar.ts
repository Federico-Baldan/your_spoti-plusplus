// Listening calendar (/calendar): month layout, keyboard moves, streak labels
// and day ranges in the user's time zone. Days are "YYYY-MM-DD" strings in the
// user's time zone (GET /api/calendar), so date math here runs on UTC dates
// and never on the browser's local time.
import type { CalendarDay, Streak } from "@/api/types";
import i18n from "@/i18n";
import { DateFormatter } from "./date";
import { formatMinutes, numberLocale } from "./format";

const DAY_MS = 24 * 60 * 60 * 1000;

/** Short month name, 0 = January (UI language). */
export function monthShort(month: number): string {
  return i18n.t(`calendar:months.${month}`);
}

export interface DayCell {
  date: string;
  /** 1–31 */
  day: number;
  count: number;
  durationMs: number;
  weekend: boolean;
}

function pad(n: number): string {
  return String(n).padStart(2, "0");
}

/** UTC midnight ms → "YYYY-MM-DD" */
export function utcToDay(ms: number): string {
  const d = new Date(ms);
  return `${d.getUTCFullYear()}-${pad(d.getUTCMonth() + 1)}-${pad(d.getUTCDate())}`;
}

/** "YYYY-MM-DD" → UTC midnight ms (NaN if invalid). */
export function dayToUtc(day: string): number {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(day);
  if (!m) return Number.NaN;
  const ms = Date.UTC(Number(m[1]), Number(m[2]) - 1, Number(m[3]));
  // "2026-02-30" is not 2 March: what comes back must be what was read.
  return utcToDay(ms) === day ? ms : Number.NaN;
}

export function addDay(day: string, n: number): string {
  return utcToDay(dayToUtc(day) + n * DAY_MS);
}

/** Local Date of that calendar day (for formatting only). */
export function dayToLocalDate(day: string): Date {
  const d = new Date(dayToUtc(day));
  return new Date(d.getUTCFullYear(), d.getUTCMonth(), d.getUTCDate());
}

const daysIn = (year: number, month: number) =>
  new Date(Date.UTC(year, month + 1, 0)).getUTCDate();

/** The year as twelve months of days. */
export function buildYearGrid(year: number, days: CalendarDay[]): DayCell[][] {
  const byDate = new Map(days.map((d) => [d.date, d]));
  return Array.from({ length: 12 }, (_, month) =>
    Array.from({ length: daysIn(year, month) }, (_, i) => {
      const date = utcToDay(Date.UTC(year, month, i + 1));
      const d = byDate.get(date);
      const weekday = new Date(dayToUtc(date)).getUTCDay();
      return {
        date,
        day: i + 1,
        count: d?.count ?? 0,
        durationMs: d?.durationMs ?? 0,
        weekend: weekday === 0 || weekday === 6,
      };
    }),
  );
}

/**
 * The day a key leads to from a day of the calendar: left and right one day,
 * up and down the same date a month away, Home and End the ends of the month.
 * Null when that leaves the year or there is no such day yet.
 */
export function neighbourDay(
  from: string,
  key: string,
  today: string,
): string | null {
  const year = Number(from.slice(0, 4));
  const month = Number(from.slice(5, 7)) - 1;
  const day = Number(from.slice(8));
  const at = (m: number, d: number) =>
    utcToDay(Date.UTC(year, m, Math.min(d, daysIn(year, m))));
  let to: string;
  if (key === "ArrowLeft") to = addDay(from, -1);
  else if (key === "ArrowRight") to = addDay(from, 1);
  else if (key === "ArrowUp" && month > 0) to = at(month - 1, day);
  else if (key === "ArrowDown" && month < 11) to = at(month + 1, day);
  else if (key === "Home") to = at(month, 1);
  else if (key === "End") to = at(month, 31);
  else return null;
  if (!to.startsWith(`${year}-`)) return null;
  if (to <= today) return to;
  // Never on a day still to come: today, if the move goes towards it.
  return from < today && key !== "ArrowRight" ? today : null;
}

/** Ms by which the time zone is ahead of UTC at that instant. */
function zoneOffset(instant: number, timeZone: string): number {
  const parts = new Intl.DateTimeFormat("en-US", {
    timeZone,
    hourCycle: "h23",
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  }).formatToParts(new Date(instant));
  const get = (type: string) =>
    Number(parts.find((p) => p.type === type)?.value);
  const asUtc = Date.UTC(
    get("year"),
    get("month") - 1,
    get("day"),
    get("hour"),
    get("minute"),
    get("second"),
  );
  return asUtc - Math.floor(instant / 1000) * 1000;
}

/**
 * Instant of 00:00 of that day in the time zone (browser time zone if unknown),
 * or of the first hour where the clock skips midnight.
 */
export function zonedMidnight(
  day: string,
  timeZone: string | null | undefined,
): Date {
  const utc = dayToUtc(day);
  if (timeZone) {
    try {
      const first = utc - zoneOffset(utc, timeZone);
      const second = utc - zoneOffset(first, timeZone); // across DST changes
      // A skipped midnight leaves one of the two on the day before.
      const onDay = [first, second].filter(
        (t) => todayIn(timeZone, new Date(t)) === day,
      );
      return new Date(onDay.length ? Math.min(...onDay) : second);
    } catch {
      // unknown time zone: fall through
    }
  }
  return dayToLocalDate(day);
}

/** Start and end (inclusive, last ms) of a user-time-zone day, for gethistory. */
export function zonedDayRange(
  day: string,
  timeZone: string | null | undefined,
): { start: Date; end: Date } {
  const start = zonedMidnight(day, timeZone);
  const next = zonedMidnight(addDay(day, 1), timeZone);
  return { start, end: new Date(next.getTime() - 1) };
}

/** Today as "YYYY-MM-DD" in the time zone. */
export function todayIn(
  timeZone: string | null | undefined,
  now = new Date(),
): string {
  try {
    const parts = new Intl.DateTimeFormat("en-CA", {
      timeZone: timeZone || undefined,
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
    }).formatToParts(now);
    const get = (type: string) =>
      parts.find((p) => p.type === type)?.value ?? "";
    return `${get("year")}-${get("month")}-${get("day")}`;
  } catch {
    return `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`;
  }
}

/** Days of the year that have passed up to today (all days for past years). */
export function daysSoFar(year: number, today: string): number {
  const ty = Number(today.slice(0, 4));
  if (year > ty) return 0;
  const end = year < ty ? Date.UTC(year, 11, 31) : dayToUtc(today);
  return Math.round((end - Date.UTC(year, 0, 1)) / DAY_MS) + 1;
}

export function dayCountLabel(n: number): string {
  return i18n.t("calendar:days", {
    count: n,
    n: new Intl.NumberFormat(numberLocale()).format(n),
  });
}

/** "03.03. – 14.03.2026", "28.12.2025 – 04.01.2026" or one day. */
export function formatDayRange(start: string, end: string): string {
  const s = dayToLocalDate(start);
  const e = dayToLocalDate(end);
  if (start === end) return DateFormatter.dayMonthYear(e);
  if (s.getFullYear() === e.getFullYear())
    return `${DateFormatter.dayMonth(s)} – ${DateFormatter.dayMonthYear(e)}`;
  return `${DateFormatter.dayMonthYear(s)} – ${DateFormatter.dayMonthYear(e)}`;
}

/** Tile text of a streak. */
export function streakDisplay(s: Streak | null): {
  value: string;
  detail: string;
} {
  if (!s || s.days <= 0)
    return { value: "–", detail: i18n.t("calendar:streak.none") };
  return {
    value: dayCountLabel(s.days),
    detail: formatDayRange(s.start, s.end),
  };
}

/** Hint for the current streak: still open today? */
export function currentStreakHint(s: Streak | null, today: string): string {
  if (!s || s.days <= 0) return i18n.t("calendar:streak.startHint");
  if (s.end === today)
    return i18n.t("calendar:streak.activeToday", {
      date: DateFormatter.dayMonthYear(dayToLocalDate(s.start)),
    });
  return i18n.t("calendar:streak.notYetToday");
}

/** "1 Min." style minutes for the tooltip. */
export function minutesLabel(ms: number): string {
  return i18n.t("calendar:minutes", { n: formatMinutes(ms) });
}
