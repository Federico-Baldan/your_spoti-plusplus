import { useId, useState } from "react";
import { CalendarRange, Check } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { toggleClass } from "@/components/ui/toggle-class";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { todayIn, zonedDayRange } from "@/lib/calendar";
import { fromInputDate, getDateZone, intervalToDisplay } from "@/lib/date";
import {
  INTERVAL_OPTIONS,
  customRangePresets,
  detailFromName,
  detailKey,
  presetLabel,
  type IntervalDetail,
} from "@/lib/intervals";
import { cn } from "@/lib/utils";

interface Props {
  value: IntervalDetail;
  onChange: (detail: IntervalDetail) => void;
  /** Always the compact select (narrow places). */
  compact?: boolean;
  className?: string;
}

/**
 * Interval presets (Heute, Diese Woche, Dieser Monat, Dieses Jahr, Gesamt)
 * plus "Eigener Zeitraum". Segmented control on wide screens, select on narrow.
 */
export function IntervalSelector({
  value,
  onChange,
  compact,
  className,
}: Props) {
  const { t } = useTranslation("components");
  const [customOpen, setCustomOpen] = useState(false);
  const key = detailKey(value);
  const customLabel =
    value.type === "custom"
      ? intervalToDisplay(value.start, value.end)
      : t("common:intervals.custom");

  const select = (
    <Select
      value={key}
      onValueChange={(v) => {
        if (v === "custom") setCustomOpen(true);
        else
          onChange(
            detailFromName(v as (typeof INTERVAL_OPTIONS)[number]["name"]),
          );
      }}
    >
      <SelectTrigger
        className="w-full min-w-44"
        aria-label={t("intervalSelector.label")}
      >
        <SelectValue />
      </SelectTrigger>
      <SelectContent position="popper">
        {INTERVAL_OPTIONS.map((o) => (
          <SelectItem key={o.name} value={o.name}>
            {presetLabel(o.name)}
          </SelectItem>
        ))}
        <SelectItem value="custom">{customLabel}</SelectItem>
      </SelectContent>
    </Select>
  );

  // Five presets share one row on phones; "Custom" gets its own below.
  return (
    <div className={className}>
      {compact ? (
        select
      ) : (
        <div
          role="radiogroup"
          aria-label={t("intervalSelector.label")}
          className="grid grid-cols-[repeat(5,auto)] gap-1 sm:flex sm:flex-wrap"
        >
          {INTERVAL_OPTIONS.map((o) => (
            <button
              key={o.name}
              type="button"
              role="radio"
              aria-checked={key === o.name}
              onClick={() => onChange(detailFromName(o.name))}
              className={cn(toggleClass(key === o.name), "px-1 sm:px-4")}
            >
              {t(`intervalSelector.short.${o.name}`)}
            </button>
          ))}
          <button
            type="button"
            role="radio"
            aria-checked={key === "custom"}
            aria-haspopup="dialog"
            onClick={() => setCustomOpen(true)}
            className={cn(
              toggleClass(key === "custom"),
              "col-span-full inline-flex items-center gap-2 justify-self-start px-3 sm:px-4",
              key !== "custom" &&
                "max-sm:border-transparent max-sm:px-0 max-sm:underline max-sm:underline-offset-4",
            )}
          >
            <CalendarRange className="size-4 shrink-0" aria-hidden />
            {key === "custom"
              ? customLabel
              : t("intervalSelector.short.custom")}
          </button>
        </div>
      )}
      {customOpen && (
        <CustomRangeDialog
          initial={value.type === "custom" ? value : undefined}
          onClose={() => setCustomOpen(false)}
          onApply={(start, end) => {
            onChange({ type: "custom", start, end });
            setCustomOpen(false);
          }}
        />
      )}
    </div>
  );
}

export function CustomRangeDialog({
  initial,
  onClose,
  onApply,
}: {
  initial?: { start: Date; end: Date };
  onClose: () => void;
  onApply: (start: Date, end: Date) => void;
}) {
  const { t } = useTranslation("components");
  const presets = customRangePresets();
  // Days are days of the statistics' time zone.
  const zone = getDateZone();
  const inputDate = (d: Date) => todayIn(zone, d);
  const [start, setStart] = useState(initial ? inputDate(initial.start) : "");
  const [end, setEnd] = useState(() =>
    inputDate(initial ? initial.end : new Date()),
  );
  const [preset, setPreset] = useState<{
    start: Date;
    end: Date;
    label: string;
  } | null>(null);
  const startId = useId();
  const endId = useId();

  const s = fromInputDate(start);
  const e = fromInputDate(end);
  const invalid = !preset && (!s || !e || s.getTime() > e.getTime());

  const apply = () => {
    if (preset) onApply(preset.start, preset.end);
    else if (s && e && s.getTime() <= e.getTime())
      onApply(zonedDayRange(start, zone).start, zonedDayRange(end, zone).end);
  };

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>{t("common:intervals.custom")}</DialogTitle>
          <DialogDescription>
            {t("intervalSelector.description")}
          </DialogDescription>
        </DialogHeader>
        <div className="grid gap-5 sm:grid-cols-[minmax(0,13rem)_1fr]">
          <ul
            className="-mx-1 grid max-h-72 content-start gap-0.5 overflow-y-auto"
            aria-label={t("intervalSelector.presets")}
          >
            {presets.map((p) => {
              const active = preset?.label === p.label;
              return (
                <li key={p.label}>
                  <button
                    type="button"
                    aria-pressed={active}
                    onClick={() => {
                      setPreset(p);
                      setStart(inputDate(p.start));
                      setEnd(inputDate(p.end));
                    }}
                    className={cn(
                      "text-ui flex min-h-10 w-full cursor-pointer items-center justify-between rounded-md px-3 py-1.5 text-left -outline-offset-2",
                      active ? "bg-accent font-semibold" : "hover:bg-accent/60",
                    )}
                  >
                    {p.label}
                    {active && (
                      <Check className="size-4" strokeWidth={3} aria-hidden />
                    )}
                  </button>
                </li>
              );
            })}
          </ul>
          <div className="grid content-start gap-4 border-t pt-4 sm:border-t-0 sm:border-l sm:pt-0 sm:pl-5">
            <div className="grid gap-1.5">
              <Label htmlFor={startId}>{t("intervalSelector.from")}</Label>
              <Input
                id={startId}
                type="date"
                value={start}
                max={end || undefined}
                onChange={(ev) => {
                  setPreset(null);
                  setStart(ev.target.value);
                }}
              />
            </div>
            <div className="grid gap-1.5">
              <Label htmlFor={endId}>{t("intervalSelector.to")}</Label>
              <Input
                id={endId}
                type="date"
                value={end}
                min={start || undefined}
                onChange={(ev) => {
                  setPreset(null);
                  setEnd(ev.target.value);
                }}
              />
            </div>
            {!preset && s && e && s.getTime() > e.getTime() && (
              <p className="text-meta text-bad">
                {t("intervalSelector.startAfterEnd")}
              </p>
            )}
          </div>
        </div>
        <DialogFooter>
          <Button variant="ghost" onClick={onClose}>
            {t("common:actions.cancel")}
          </Button>
          <Button onClick={apply} disabled={invalid}>
            {t("intervalSelector.apply")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
