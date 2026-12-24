/** What a day says, wherever it is drawn. */
import i18n from "@/i18n";
import { dayToLocalDate, minutesLabel, type DayCell } from "@/lib/calendar";
import { DateFormatter } from "@/lib/date";
import { formatNumber } from "@/lib/format";
import type { Streak } from "@/api/types";

export interface CalendarViewProps {
  /** Twelve months of days (lib/calendar buildYearGrid). */
  months: DayCell[][];
  selected: string | null;
  onSelect: (date: string) => void;
  /** "YYYY-MM-DD" in the user's time zone; later days are the future. */
  today: string;
  /** The longest streak of the year. */
  streak: Streak | null;
  topDay: string | null;
  /** Fade every day outside the longest streak. */
  streakFocus: boolean;
}

export const inStreak = (date: string, s: Streak | null) =>
  s !== null && date >= s.start && date <= s.end;

export const playsText = (n: number) =>
  i18n.t("calendar:playCount", { count: n, n: formatNumber(n) });

export const monthName = (date: string) =>
  DateFormatter.month(dayToLocalDate(date));

export const monthTotal = (days: DayCell[]) =>
  days.reduce((a, d) => a + d.count, 0);

export function dayLabel(
  c: DayCell,
  today: string,
  streak: Streak | null,
): string {
  const date = DateFormatter.longDate(dayToLocalDate(c.date));
  if (c.date > today) return i18n.t("calendar:day.future", { date });
  if (c.count === 0) return i18n.t("calendar:day.empty", { date });
  const label = i18n.t("calendar:day.label", {
    date,
    plays: playsText(c.count),
    minutes: minutesLabel(c.durationMs),
  });
  return inStreak(c.date, streak)
    ? i18n.t("calendar:day.inStreak", { label })
    : label;
}
