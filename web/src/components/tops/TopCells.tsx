import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { ShareLine } from "@/components/ShareLine";
import { formatDuration, formatNumber, formatPercent } from "@/lib/format";
import { percentOf } from "@/lib/stats";
import { cn } from "@/lib/utils";

/** Row of a top ledger; `grid` gives the columns (phone and from 900px). */
export const topRowClass =
  "grid min-h-14 items-center gap-x-2 py-2 min-[56.25rem]:gap-x-3";

/** Cells that only exist from 900px up. */
export const wide = "hidden min-[56.25rem]:block";

/** Header row of a top table; hidden on phones, where rows label themselves. */
export function TopHeader({
  className,
  children,
}: {
  className: string;
  children: ReactNode;
}) {
  return (
    <div
      role="row"
      className={cn(
        "text-meta text-muted-foreground hidden items-end gap-x-3 pb-2 min-[56.25rem]:grid",
        className,
      )}
    >
      {children}
    </div>
  );
}

export function ColumnHeader({
  children,
  className,
}: {
  children?: ReactNode;
  className?: string;
}) {
  return (
    <span role="columnheader" className={className}>
      {children}
    </span>
  );
}

export function Cell({
  children,
  className,
}: {
  children?: ReactNode;
  className?: string;
}) {
  return (
    <span role="gridcell" className={cn("min-w-0", className)}>
      {children}
    </span>
  );
}

export function RankCell({ rank }: { rank: number }) {
  const { t } = useTranslation("stats");
  return (
    <Cell className="figure text-figure text-muted-foreground">
      <span aria-label={t("rankCell.label", { rank })}>{rank}</span>
    </Cell>
  );
}

/** Number of plays; the first three are set larger. */
export function CountCell({ count, top }: { count: number; top?: boolean }) {
  return (
    <Cell className="text-right">
      <span
        className={cn(
          "figure text-figure",
          top && "min-[56.25rem]:text-[2rem]",
        )}
      >
        {formatNumber(count)}
      </span>
    </Cell>
  );
}

/** Listening time plus its share of the total time. */
export function DurationShare({ ms, total }: { ms: number; total: number }) {
  return (
    <Cell className={cn("tabular text-right", wide)}>
      <span className="text-ui block">{formatDuration(ms)}</span>
      <span className="text-meta text-muted-foreground block">
        {formatPercent(percentOf(ms, total))}
      </span>
    </Cell>
  );
}

/** Share of all plays, with a bar scaled to the first row. */
export function ShareCell({
  count,
  total,
  max,
}: {
  count: number;
  total: number;
  max: number;
}) {
  return (
    <Cell
      className={cn("tabular", "hidden items-center gap-3 min-[56.25rem]:flex")}
    >
      <ShareLine share={max > 0 ? count / max : 0} className="mt-0 flex-1" />
      <span className="text-meta w-16 shrink-0 text-right">
        {formatPercent(percentOf(count, total), 1, 1)}
      </span>
    </Cell>
  );
}
