import type { CSSProperties, ReactNode } from "react";
import { cn } from "@/lib/utils";

export interface LedgerColumn<T> {
  key: string;
  label: string;
  cell: (row: T, index: number) => ReactNode;
  /** Grid track from 900px (default: 6rem). */
  width?: string;
  align?: "right";
}

/**
 * A ruled table of songs: no outer border, hairline rows, numbers right.
 * Below 900px every value stays, labelled, under the song.
 */
export function Ledger<T>({
  label,
  rows,
  rowKey,
  leadLabel,
  lead,
  columns,
}: {
  label: string;
  rows: T[];
  rowKey: (row: T, index: number) => string;
  /** Header of the first column. */
  leadLabel: string;
  /** Rank, cover, title: fills the row on narrow screens. */
  lead: (row: T, index: number) => ReactNode;
  columns: LedgerColumn<T>[];
}) {
  const template = [
    "minmax(0,1fr)",
    ...columns.map((c) => c.width ?? "6rem"),
  ].join(" ");
  return (
    <div
      role="table"
      aria-label={label}
      style={{ "--cols": template } as CSSProperties}
    >
      <div
        role="row"
        className="ledger-row ledger-head text-meta text-muted-foreground pb-2"
      >
        <span role="columnheader">{leadLabel}</span>
        {columns.map((c) => (
          <span
            key={c.key}
            role="columnheader"
            className={cn(c.align === "right" && "text-right")}
          >
            {c.label}
          </span>
        ))}
      </div>
      <div role="rowgroup">
        {rows.map((row, i) => (
          <div
            key={rowKey(row, i)}
            role="row"
            className="ledger-row hover:bg-accent/50 min-h-14 border-t py-2"
          >
            <div role="cell" className="ledger-lead">
              {lead(row, i)}
            </div>
            {columns.map((c) => (
              <div
                key={c.key}
                role="cell"
                className={cn(
                  "text-ui tabular min-w-0",
                  c.align === "right" && "min-[56.25rem]:text-right",
                )}
              >
                <span className="ledger-label text-meta text-muted-foreground">
                  {c.label}:{" "}
                </span>
                {c.cell(row, i)}
              </div>
            ))}
          </div>
        ))}
      </div>
    </div>
  );
}
