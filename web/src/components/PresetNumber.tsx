import { useEffect, useId, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Input } from "@/components/ui/input";
import { toggleClass } from "@/components/ui/toggle-class";
import { cn } from "@/lib/utils";

/** A typed number is applied after this pause (or on Enter and blur). */
const IDLE_MS = 800;

/** Preset buttons plus a number field (e.g. 90 / 180 / 365 Tage). */
export function PresetNumber({
  value,
  presets,
  onChange,
  label,
  unit,
  min,
  max,
  disabled,
}: {
  value: number;
  presets: number[];
  onChange: (n: number) => void;
  label: string;
  unit: string;
  min: number;
  max: number;
  disabled?: boolean;
}) {
  const { t } = useTranslation("components");
  const id = useId();
  // The text while it is being edited: it may be empty or half typed.
  const [draft, setDraft] = useState<string | null>(null);
  const change = useRef(onChange);
  useEffect(() => {
    change.current = onChange;
  });
  const typed =
    draft === null || draft.trim() === "" ? NaN : Math.floor(Number(draft));

  useEffect(() => {
    if (!(typed >= min && typed <= max) || typed === value) return;
    const timer = setTimeout(() => change.current(typed), IDLE_MS);
    return () => clearTimeout(timer);
  }, [typed, min, max, value]);

  const commit = () => {
    if (Number.isFinite(typed)) {
      const n = Math.max(min, Math.min(max, typed));
      if (n !== value) onChange(n);
    }
    setDraft(null);
  };

  return (
    <div
      className={cn(
        "flex flex-wrap items-center gap-1.5",
        disabled && "opacity-50",
      )}
    >
      <div
        role="radiogroup"
        aria-label={label}
        className="flex flex-wrap gap-1"
      >
        {presets.map((p) => {
          const active = value === p;
          return (
            <button
              key={p}
              type="button"
              role="radio"
              aria-checked={active}
              disabled={disabled}
              onClick={() => {
                setDraft(null);
                onChange(p);
              }}
              className={cn(toggleClass(active), "tabular min-w-12")}
            >
              {p}
            </button>
          );
        })}
      </div>
      <label htmlFor={id} className="sr-only">
        {t("presetNumber.customValue", { label })}
      </label>
      {/* <Input> wraps itself in a full-width div: size it from outside. */}
      <div className="w-20 shrink-0">
        <Input
          id={id}
          type="number"
          inputMode="numeric"
          min={min}
          max={max}
          value={draft ?? value}
          disabled={disabled}
          onChange={(e) => setDraft(e.target.value)}
          onBlur={commit}
          onKeyDown={(e) => {
            if (e.key === "Enter") commit();
          }}
          className="tabular"
        />
      </div>
      <span className="text-meta text-muted-foreground">{unit}</span>
    </div>
  );
}
