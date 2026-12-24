import type { ReactNode } from "react";

/** A tooltip above a mark of a hand drawn chart, kept inside its width. */
export function ChartTip({
  x,
  y,
  children,
}: {
  x: number;
  y: number;
  children: ReactNode;
}) {
  return (
    <div
      role="tooltip"
      className="pointer-events-none absolute z-10 w-max max-w-[min(18rem,100%)]"
      style={{
        left: `${x}%`,
        top: y - 8,
        transform: `translate(-${x}%, -100%)`,
      }}
    >
      {children}
    </div>
  );
}
