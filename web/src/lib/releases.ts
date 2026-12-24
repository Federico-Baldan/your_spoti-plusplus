import type { Release } from "@/api/types";
import { DateFormatter, localDate } from "@/lib/date";

export type ReleaseGroup = "week" | "month" | "earlier";

/**
 * Which part of the list a release belongs to. All dates are "YYYY-MM-DD"
 * (or shorter, by precision) in the user's timezone; a week starts on Monday.
 */
export function releaseGroup(
  date: string,
  precision: Release["precision"],
  today: string,
): ReleaseGroup {
  if (precision === "day") {
    const [y = 1970, m = 1, d = 1] = today.split("-").map(Number);
    const weekday = new Date(Date.UTC(y, m - 1, d)).getUTCDay();
    const monday = new Date(Date.UTC(y, m - 1, d - ((weekday + 6) % 7)))
      .toISOString()
      .slice(0, 10);
    if (date >= monday) return "week";
  }
  if (precision !== "year" && date.slice(0, 7) === today.slice(0, 7))
    return "month";
  return "earlier";
}

export function releaseDate(r: Release): string {
  if (r.precision === "year") return r.releaseDate;
  if (r.precision === "month")
    return DateFormatter.monthYear(localDate(`${r.releaseDate}-01`));
  return DateFormatter.dayMonthYear(localDate(r.releaseDate));
}
