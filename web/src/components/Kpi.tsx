import type { CSSProperties, ReactNode } from "react";
import { ArrowDown, ArrowUp, Minus } from "lucide-react";
import { Trans, useTranslation } from "react-i18next";
import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

/** Ruled row of large figures. `children` are <Kpi> cells. */
export function KpiRow({
  count,
  children,
  className,
  ...props
}: {
  count: number;
  children: ReactNode;
  className?: string;
  role?: string;
  "aria-label"?: string;
}) {
  return (
    <div
      className={cn("kpis", count > 4 && "kpis-many", className)}
      style={{ "--k": count } as CSSProperties}
      {...props}
    >
      {children}
    </div>
  );
}

interface KpiProps {
  label: ReactNode;
  value?: ReactNode;
  note?: ReactNode;
  /** Percent change vs. the previous period (getPercentMore). */
  delta?: number;
  /** The compared period. */
  deltaHint?: string;
  loading?: boolean;
  /** As a button that stays pressed (highlights something below). */
  pressed?: boolean;
  onToggle?: () => void;
  /** As a tab that switches the chart below. */
  selected?: boolean;
  onSelect?: () => void;
}

export function Kpi({
  label,
  value,
  note,
  delta,
  deltaHint,
  loading,
  selected,
  onSelect,
  pressed,
  onToggle,
}: KpiProps) {
  const body = (
    <>
      <span className="text-meta text-muted-foreground block">{label}</span>
      {loading ? (
        <Skeleton className="mt-2 h-9 w-28" />
      ) : (
        <>
          <span
            className={cn(
              "figure mt-1 block leading-none break-words sm:text-figure-lg",
              // A date or a long duration must fit half a phone screen.
              typeof value === "string" && value.length > 8
                ? "text-[1.5rem]"
                : "text-[2rem]",
            )}
          >
            {value}
          </span>
          {note && (
            <span className="text-meta text-muted-foreground mt-1.5 block">
              {note}
            </span>
          )}
          {delta !== undefined && (
            <Delta value={delta} hint={deltaHint} className="mt-1.5" />
          )}
        </>
      )}
    </>
  );
  if (onToggle)
    return (
      <button
        type="button"
        aria-pressed={pressed}
        onClick={onToggle}
        className={cn(
          "hover:bg-accent flex cursor-pointer flex-col justify-start text-left -outline-offset-2",
          pressed && "shadow-[inset_0_-3px_0_var(--signal)]",
        )}
      >
        {body}
      </button>
    );
  if (onSelect)
    return (
      <button
        type="button"
        role="tab"
        aria-selected={selected}
        onClick={onSelect}
        className={cn(
          // a button centres its content: keep it at the top like the plain figures
          "hover:bg-accent flex flex-col justify-start text-left -outline-offset-2",
          selected && "shadow-[inset_0_-3px_0_var(--signal)]",
        )}
      >
        {body}
      </button>
    );
  return <div>{body}</div>;
}

/** Change as an arrow and words; color is never the only cue. */
export function Delta({
  value,
  hint,
  className,
}: {
  value: number;
  hint?: string;
  className?: string;
}) {
  const { t } = useTranslation("components");
  const Icon = value > 0 ? ArrowUp : value < 0 ? ArrowDown : Minus;
  const period = hint ?? t("statTile.previousPeriod");
  return (
    <span
      className={cn(
        "text-meta text-muted-foreground flex items-start gap-1",
        className,
      )}
    >
      <Icon
        className={cn(
          "mt-0.5 size-4 shrink-0",
          value > 0 && "text-good",
          value < 0 && "text-bad",
        )}
        aria-hidden
      />
      <span>
        {value === 0 ? (
          t("statTile.same", { period })
        ) : (
          <Trans
            t={t}
            i18nKey={value > 0 ? "statTile.moreBy" : "statTile.lessBy"}
            values={{ period, percent: Math.round(Math.abs(value)) }}
            components={{
              change: <span className={value > 0 ? "text-good" : "text-bad"} />,
            }}
          />
        )}
      </span>
    </span>
  );
}
