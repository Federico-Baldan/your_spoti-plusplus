import type { ReactNode } from "react";
import { ShareLine } from "@/components/ShareLine";
import { cn } from "@/lib/utils";

/**
 * One row of a ledger or ranked list: rank, artwork, two lines, a figure.
 * `share` (0..1) draws a proportional line under the name; the figure then has
 * one width, so the lines of a list start and end at the same place.
 */
export function RankRow({
  rank,
  cover,
  title,
  meta,
  value,
  valueNote,
  share,
  actions,
  children,
  className,
  valueClassName = "w-20",
}: {
  rank?: ReactNode;
  cover?: ReactNode;
  title: ReactNode;
  meta?: ReactNode;
  value?: ReactNode;
  valueNote?: ReactNode;
  share?: number;
  /** Width of the figure column of a list with share lines. */
  valueClassName?: string;
  actions?: ReactNode;
  /** Extra full width content under the row. */
  children?: ReactNode;
  className?: string;
}) {
  return (
    <li
      className={cn(
        "flex min-h-14 flex-wrap items-center gap-x-3 border-t py-2",
        className,
      )}
    >
      {rank !== undefined && (
        <span className="figure text-figure text-muted-foreground w-7 shrink-0">
          {rank}
        </span>
      )}
      {cover}
      <div className="min-w-0 flex-1">
        <p className="text-ui truncate font-semibold">{title}</p>
        {meta && (
          <p className="text-meta text-muted-foreground truncate">{meta}</p>
        )}
        {share !== undefined && <ShareLine share={share} />}
      </div>
      {value !== undefined && (
        <div
          className={cn(
            "shrink-0 text-right",
            share !== undefined && valueClassName,
          )}
        >
          <p className="figure text-figure whitespace-nowrap">{value}</p>
          {valueNote && (
            <p className="text-meta text-muted-foreground tabular whitespace-nowrap">
              {valueNote}
            </p>
          )}
        </div>
      )}
      {actions && (
        <div className="flex shrink-0 items-center gap-1">{actions}</div>
      )}
      {children && <div className="w-full">{children}</div>}
    </li>
  );
}
