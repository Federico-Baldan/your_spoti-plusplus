import { useState, type CSSProperties, type KeyboardEvent } from "react";
import { useTranslation } from "react-i18next";
import { ChartTip } from "@/components/charts/ChartTip";
import { monthShort, neighbourDay, type DayCell } from "@/lib/calendar";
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
import { DayTooltip } from "./DayTooltip";

/**
 * The year as twelve strips of 31 days: a bar per day, the line under them
 * runs as long as no day was missed. One tab stop; arrows move by day and by
 * month.
 */
export function MonthStrips({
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
  const byDate = new Map(days.map((d) => [d.date, d]));
  const max = Math.max(1, ...days.map((d) => d.count));
  const [moved, setMoved] = useState<string | null>(null);
  const [tip, setTip] = useState<{ day: DayCell; x: number; y: number } | null>(
    null,
  );
  const lastPlayed = days.filter((d) => d.count > 0).at(-1)?.date;
  const cursor =
    [moved, selected, topDay, lastPlayed].find((d) => d && byDate.has(d)) ??
    days[0]?.date;

  const show = (day: DayCell, el: HTMLElement) => {
    const root = el.closest<HTMLElement>(".cal");
    if (!root) return;
    const box = root.getBoundingClientRect();
    const r = el.getBoundingClientRect();
    const x = box.width
      ? ((r.left + r.width / 2 - box.left) / box.width) * 100
      : 50;
    setTip({ day, x, y: r.top - box.top });
  };

  const onKeyDown = (e: KeyboardEvent<HTMLButtonElement>, from: string) => {
    if (e.key === "Escape") return setTip(null);
    if (!/^(Arrow|Home|End)/.test(e.key)) return;
    e.preventDefault();
    const to = neighbourDay(from, e.key, today);
    if (!to) return;
    e.currentTarget
      .closest(".cal")
      ?.querySelector<HTMLElement>(`[data-date="${to}"]`)
      ?.focus();
  };

  return (
    <div className={cn("cal relative", streakFocus && "streak-focus")}>
      {months.map((month) => {
        const total = monthTotal(month);
        const first = month[0]!.date;
        return (
          <div
            key={first}
            className={cn(
              "cal-row",
              month.some((d) => d.date === topDay) && "has-peak",
            )}
            role="group"
            aria-label={t("month", {
              month: monthName(first),
              plays: playsText(total),
            })}
          >
            <b aria-hidden>{monthShort(Number(first.slice(5, 7)) - 1)}</b>
            <div className="cal-days">
              {month.map((d) => {
                const future = d.date > today;
                const peak = d.date === topDay;
                const h = d.count ? Math.max(3, (d.count / max) * 40) : 2;
                return (
                  <button
                    key={d.date}
                    type="button"
                    data-date={d.date}
                    disabled={future}
                    tabIndex={d.date === cursor ? 0 : -1}
                    aria-pressed={future ? undefined : d.date === selected}
                    aria-label={dayLabel(d, today, streak)}
                    onClick={() => {
                      setMoved(d.date);
                      onSelect(d.date);
                    }}
                    onKeyDown={(e) => onKeyDown(e, d.date)}
                    onFocus={(e) => {
                      setMoved(d.date);
                      show(d, e.currentTarget);
                    }}
                    onBlur={() => setTip(null)}
                    onPointerEnter={(e) => show(d, e.currentTarget)}
                    onPointerLeave={() => setTip(null)}
                    className={cn(
                      "day",
                      d.weekend && "weekend",
                      future && "future",
                      !future && !d.count && "silent",
                      d.count > 0 && "run",
                      inStreak(d.date, streak) && "best",
                      peak && "peak",
                    )}
                    style={{ "--h": `${h}px` } as CSSProperties}
                  >
                    {peak && (
                      // Near the end of a row the words grow to the left.
                      <span
                        className={cn("flag", d.day > 20 && "flag-left")}
                        aria-hidden
                      >
                        {t("topDayFlag", { n: formatNumber(d.count) })}
                      </span>
                    )}
                    <i aria-hidden />
                  </button>
                );
              })}
            </div>
            <span className="sum" aria-hidden>
              {formatNumber(total)}
            </span>
          </div>
        );
      })}
      <div className="cal-row cal-axis-row" aria-hidden>
        <span />
        <div className="cal-axis">
          {Array.from({ length: 31 }, (_, i) => (
            <span key={i}>{i + 1}</span>
          ))}
        </div>
        <span />
      </div>
      {tip && byDate.has(tip.day.date) && (
        <ChartTip x={tip.x} y={tip.y}>
          <DayTooltip day={tip.day} />
        </ChartTip>
      )}
    </div>
  );
}
