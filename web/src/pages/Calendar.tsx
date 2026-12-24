import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { useSearchParams } from "react-router";
import { ChevronLeft, ChevronRight, X } from "lucide-react";
import { api } from "@/api/endpoints";
import type { CalendarViewProps } from "@/components/calendar/day";
import { MonthList } from "@/components/calendar/MonthList";
import { MonthStrips } from "@/components/calendar/MonthStrips";
import { ChartCard, SeriesKey } from "@/components/charts/chart-kit";
import { History } from "@/components/History";
import { PageHeader } from "@/components/PageHeader";
import { Kpi, KpiRow } from "@/components/Kpi";
import { ErrorState } from "@/components/States";
import { Button } from "@/components/ui/button";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { useApp } from "@/context/app-context";
import { useMediaQuery } from "@/hooks/use-media-query";
import {
  buildYearGrid,
  currentStreakHint,
  dayToLocalDate,
  dayToUtc,
  daysSoFar,
  minutesLabel,
  streakDisplay,
  todayIn,
  zonedDayRange,
} from "@/lib/calendar";
import { DateFormatter } from "@/lib/date";
import { formatDuration, formatMinutes, formatNumber } from "@/lib/format";
import { cn } from "@/lib/utils";

export default function Calendar() {
  const { t } = useTranslation("calendar");
  const { user } = useApp();
  const [params, setParams] = useSearchParams();
  const fallbackTz = user?.settings.timezone ?? undefined;
  const currentYear = Number(todayIn(fallbackTz).slice(0, 4));
  const yearParam = Number(params.get("year"));
  const year =
    Number.isInteger(yearParam) && yearParam > 1900 && yearParam < 3000
      ? yearParam
      : currentYear;
  const dayParam = params.get("day");
  const day =
    dayParam &&
    !Number.isNaN(dayToUtc(dayParam)) &&
    dayParam.startsWith(`${year}-`)
      ? dayParam
      : null;

  const q = useQuery({
    queryKey: ["calendar", year],
    queryFn: () => api.calendar(year),
    placeholderData: keepPreviousData,
  });
  const data = q.data;
  const timezone = data?.timezone ?? fallbackTz;
  const today = todayIn(timezone);
  const grid = useMemo(
    () => (data ? buildYearGrid(data.year, data.days) : null),
    [data],
  );
  const years = useMemo(() => {
    const set = new Set([...(data?.years ?? []), year]);
    return [...set].sort((a, b) => a - b);
  }, [data?.years, year]);

  const update = (patch: { year?: number; day?: string | null }) => {
    const next = new URLSearchParams(params);
    if (patch.year !== undefined) {
      next.set("year", String(patch.year));
      next.delete("day");
    }
    if (patch.day !== undefined) {
      if (patch.day) next.set("day", patch.day);
      else next.delete("day");
    }
    setParams(next, { replace: true });
  };

  const yearIdx = years.indexOf(year);
  const prevYear = yearIdx > 0 ? years[yearIdx - 1] : undefined;
  const nextYear =
    yearIdx >= 0 && yearIdx < years.length - 1 ? years[yearIdx + 1] : undefined;
  const loading = q.isLoading;
  const stale = q.isPlaceholderData;
  const range = day ? zonedDayRange(day, timezone) : null;

  const longest = streakDisplay(data?.longestStreak ?? null);
  const ever = streakDisplay(data?.longestStreakEver ?? null);
  const current = streakDisplay(data?.currentStreak ?? null);
  const [streakFocus, setStreakFocus] = useState(false);

  return (
    <>
      <PageHeader
        title={t("title")}
        subtitle={t("subtitle")}
        showInterval={false}
        actions={
          <div className="flex items-center gap-1.5">
            <Button
              variant="outline"
              size="icon"
              disabled={prevYear === undefined}
              onClick={() =>
                prevYear !== undefined && update({ year: prevYear })
              }
              aria-label={t("prevYear")}
            >
              <ChevronLeft className="size-4" />
            </Button>
            <Select
              value={String(year)}
              onValueChange={(v) => update({ year: Number(v) })}
            >
              <SelectTrigger className="w-28" aria-label={t("selectYear")}>
                <SelectValue />
              </SelectTrigger>
              <SelectContent position="popper">
                {years.map((y) => (
                  <SelectItem key={y} value={String(y)}>
                    {y}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <Button
              variant="outline"
              size="icon"
              disabled={nextYear === undefined}
              onClick={() =>
                nextYear !== undefined && update({ year: nextYear })
              }
              aria-label={t("nextYear")}
            >
              <ChevronRight className="size-4" />
            </Button>
          </div>
        }
      />

      {/* without data every figure and streak would be a wrong statement */}
      {q.error && !data ? (
        <ErrorState error={q.error} retry={() => void q.refetch()} />
      ) : (
        <div
          className={cn(
            "grid gap-12 transition-opacity",
            stale && "opacity-60",
          )}
        >
          <section aria-label={t("stats.label")}>
            <KpiRow count={6}>
              <Kpi
                label={t("stats.plays", { year })}
                loading={loading}
                value={data && formatNumber(data.totals.count)}
                note={data && formatDuration(data.totals.durationMs)}
              />
              <Kpi
                label={t("stats.activeDays")}
                loading={loading}
                value={data && formatNumber(data.totals.activeDays)}
                note={
                  data &&
                  t("stats.ofDays", {
                    n: formatNumber(daysSoFar(data.year, today)),
                  })
                }
              />
              <Kpi
                label={t("stats.topDay")}
                loading={loading}
                value={
                  data &&
                  (data.topDay
                    ? t("stats.topDayPlays", {
                        count: data.topDay.count,
                        n: formatNumber(data.topDay.count),
                      })
                    : "–")
                }
                note={
                  data?.topDay && (
                    <button
                      type="button"
                      className="hover:text-foreground hit-44 cursor-pointer text-left underline underline-offset-4"
                      onClick={() => update({ day: data.topDay!.date })}
                    >
                      {DateFormatter.dayMonthYear(
                        dayToLocalDate(data.topDay.date),
                      )}
                      , {minutesLabel(data.topDay.durationMs)}
                    </button>
                  )
                }
              />
              <Kpi
                label={t("stats.longestStreak", { year })}
                loading={loading}
                value={longest.value}
                note={
                  data?.longestStreak ? (
                    // looks like the control it is
                    <span className="underline underline-offset-4">
                      {longest.detail}
                    </span>
                  ) : (
                    longest.detail
                  )
                }
                pressed={streakFocus}
                onToggle={
                  data?.longestStreak
                    ? () => setStreakFocus((on) => !on)
                    : undefined
                }
              />
              <Kpi
                label={t("stats.longestStreakEver")}
                loading={loading}
                value={ever.value}
                note={ever.detail}
              />
              <Kpi
                label={t("stats.currentStreak")}
                loading={loading}
                value={current.value}
                note={data && currentStreakHint(data.currentStreak, today)}
              />
            </KpiRow>
          </section>

          <div
            className={cn(
              "grid items-start gap-x-8 gap-y-12",
              day && "xl:grid-cols-[minmax(0,1fr)_18rem]",
            )}
          >
            <ChartCard
              title={t("panel.title", { year })}
              description={
                <>
                  {t("panel.description")}
                  {timezone && <> {t("panel.timezone", { timezone })}</>}
                </>
              }
              loading={loading || !grid}
              fit
              height={480}
              table={{
                columns: [
                  t("table.date"),
                  t("table.plays"),
                  t("table.minutes"),
                ],
                rows: (grid ?? [])
                  .flat()
                  .filter((d) => d.date <= today)
                  .map((d) => [
                    DateFormatter.dayMonthYear(dayToLocalDate(d.date)),
                    formatNumber(d.count),
                    formatMinutes(d.durationMs),
                  ]),
              }}
              footer={<CalendarKey />}
            >
              {grid && (
                <CalendarView
                  key={grid[0]![0]!.date}
                  months={grid}
                  selected={day}
                  onSelect={(d) => update({ day: d === day ? null : d })}
                  today={today}
                  streak={data?.longestStreak ?? null}
                  topDay={data?.topDay?.date ?? null}
                  streakFocus={streakFocus}
                />
              )}
            </ChartCard>

            {day && range && (
              <div className="min-w-0">
                <History
                  key={day}
                  compact
                  fixedRange={range}
                  title={t("day.title", {
                    date: DateFormatter.longDate(dayToLocalDate(day)),
                  })}
                  description={t("day.description", {
                    timezone: timezone ?? t("day.yourTimezone"),
                  })}
                />
                <Button
                  variant="ghost"
                  className="mt-3 -ml-3"
                  onClick={() => update({ day: null })}
                >
                  <X className="size-4" aria-hidden />
                  {t("closeDay")}
                </Button>
              </div>
            )}
          </div>
        </div>
      )}
    </>
  );
}

/** Month strips from 1024px; below that a day would be thinner than a finger. */
function CalendarView(props: CalendarViewProps) {
  const wide = useMediaQuery("(min-width: 64rem)");
  return wide ? <MonthStrips {...props} /> : <MonthList {...props} />;
}

function CalendarKey() {
  const { t } = useTranslation("calendar");
  const wide = useMediaQuery("(min-width: 64rem)");
  const all = [
    { kind: "bar", label: t("legend.plays") },
    { kind: "none", label: t("legend.none") },
    { kind: "streak", label: t("legend.streak") },
    { kind: "weekend", label: t("legend.weekend") },
  ] as const;
  // Phones list the days: only the streak mark needs explaining there.
  return <SeriesKey items={wide ? [...all] : [{ ...all[0] }, { ...all[2] }]} />;
}
