import { cn } from "@/lib/utils";

/** A share (0..1) as a thin line: every line of a list on the same track. */
export function ShareLine({
  share,
  className,
}: {
  share: number;
  className?: string;
}) {
  return (
    <span aria-hidden className={cn("share", className)}>
      <span style={{ width: `${Math.max(0, Math.min(1, share)) * 100}%` }} />
    </span>
  );
}
