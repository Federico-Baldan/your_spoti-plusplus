import { useState, type CSSProperties } from "react";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Button } from "@/components/ui/button";
import { dayToLocalDate, monthShort } from "@/lib/calendar";
import { DateFormatter } from "@/lib/date";
import { formatNumber } from "@/lib/format";
import { cn } from "@/lib/utils";
import {
  dayLabel,
  inStreak,
  monthName,
  monthTotal,
  playsText,
  type CalendarViewProps,
} from "./day";

const monthIndex = (date: string) => Number(date.slice(5, 7)) - 1;

/** Narrow screens: twelve small months to pick from, one row per day. */
export function MonthList({
  months,
  selected,
  onSelect,
  today,
  streak,
  topDay,
  streakFocus,
}: CalendarViewProps) {
  const { t } = useTranslation("calendar");
  const days = months.flat();
  const max = Math.max(1, ...days.map((d) => d.count));
  // Months that have not begun have nothing to list.
  const begun = months.filter((m) => m[0]!.date <= today).length;
  const start = selected ?? topDay ?? today;
  const [picked, setPicked] = useState<number | null>(null);
  const month = Math.max(0, Math.min(begun - 1, picked ?? monthIndex(start)));
  const list = (months[month] ?? []).filter((d) => d.date <= today);
  const monthLabel = (m: number) =>
    t("month", {
      month: monthName(months[m]![0]!.date),
      plays: playsText(monthTotal(months[m]!)),
    });

  const stepper = (delta: -1 | 1) => (
    <Button
      variant="outline"
      size="icon"
      disabled={month + delta < 0 || month + delta >= begun}
      onClick={() => setPicked(month + delta)}
      aria-label={t(delta < 0 ? "prevMonth" : "nextMonth")}
    >
      {delta < 0 ? (
        <ChevronLeft className="size-4" aria-hidden />
      ) : (
        <ChevronRight className="size-4" aria-hidden />
      )}
    </Button>
  );

  return (
    <div className={cn(streakFocus && "streak-focus")}>
      <ul className="grid grid-cols-3 gap-2 sm:grid-cols-6">
        {months.map((m, i) => (
          <li key={m[0]!.date}>
            <button
              type="button"
              className="mini"
              disabled={i >= begun}
              aria-pressed={i === month}
              aria-label={monthLabel(i)}
              onClick={() => setPicked(i)}
            >
              <b aria-hidden>{monthShort(i)}</b>
              <span aria-hidden>
                {m.map((d) => (
                  <i
                    key={d.date}
                    className={cn(
                      !d.count && "silent",
                      inStreak(d.date, streak) && "best",
                    )}
                    style={{
                      height: d.count
                        ? Math.max(2, (d.count / max) * 24)
                        : d.date <= today
                          ? 1
                          : 0,
                    }}
                  />
                ))}
              </span>
            </button>
          </li>
        ))}
      </ul>
      {begun > 0 && (
        <>
          <div className="mt-6 mb-2 flex items-center justify-between gap-3">
            <h3 className="text-section font-bold" aria-live="polite">
              {monthName(months[month]![0]!.date)}
            </h3>
            <div className="flex gap-2">
              {stepper(-1)}
              {stepper(1)}
            </div>
          </div>
          <ol className="daylist">
            {list.map((d) => (
              <li key={d.date}>
                <button
                  type="button"
                  data-date={d.date}
                  aria-pressed={d.date === selected}
                  aria-label={dayLabel(d, today, streak)}
                  onClick={() => onSelect(d.date)}
                  className={cn(
                    d.weekend && "weekend",
                    !d.count && "silent",
                    inStreak(d.date, streak) && "best",
                  )}
                >
                  <span>
                    {DateFormatter.weekdayShort(dayToLocalDate(d.date))} {d.day}
                  </span>
                  <span>
                    <i
                      style={
                        d.count
                          ? ({
                              width: `${(d.count / max) * 100}%`,
                              // One scale along the row's full width.
                              backgroundSize: `${(max / d.count) * 100}% 100%`,
                            } as CSSProperties)
                          : undefined
                      }
                    />
                  </span>
                  <b>{formatNumber(d.count)}</b>
                </button>
              </li>
            ))}
          </ol>
        </>
      )}
    </div>
  );
}
