import i18n from "@/i18n";
import type { SeriesPoint } from "@/lib/stats";
import { currentBucket, type PreviousColumn } from "@/lib/time-axis";
import type { KeyKind } from "./chart-kit";

/** What the marks of a column chart over time mean, for its SeriesKey. */
export function seriesKey(
  data: (SeriesPoint & { y: number })[],
  label: string,
  previous: (PreviousColumn | undefined)[],
  average: number | null,
  format: (v: number) => string,
  marked = false,
): { kind: KeyKind; label: string }[] {
  const items: { kind: KeyKind; label: string }[] = [{ kind: "bar", label }];
  if (previous.length > 0)
    items.push({
      kind: marked ? "mark" : "ghost",
      label: i18n.t("charts:series.previous"),
    });
  const open = data.find((d) => d.x === currentBucket(data));
  if (open && open.y > 0)
    items.push({
      kind: "open",
      label: i18n.t(`charts:series.open.${open.precision}`),
    });
  if (average !== null && data[0])
    items.push({
      kind: "average",
      label: i18n.t(`charts:series.average.${data[0].precision}`, {
        value: format(
          average < 10 ? Math.round(average * 10) / 10 : Math.round(average),
        ),
      }),
    });
  return items;
}
