import { TooltipBox } from "@/components/charts/chart-kit";
import i18n from "@/i18n";
import { dayToLocalDate, minutesLabel, type DayCell } from "@/lib/calendar";
import { DateFormatter } from "@/lib/date";
import { formatNumber } from "@/lib/format";

export function DayTooltip({ day }: { day: DayCell }) {
  return (
    <TooltipBox
      title={DateFormatter.longDate(dayToLocalDate(day.date))}
      rows={
        day.count === 0
          ? [{ value: "–", label: i18n.t("calendar:legend.none") }]
          : [
              {
                label: i18n.t("calendar:day.plays", { count: day.count }),
                value: formatNumber(day.count),
              },
              {
                label: i18n.t("calendar:day.listened"),
                value: minutesLabel(day.durationMs),
              },
            ]
      }
    />
  );
}
