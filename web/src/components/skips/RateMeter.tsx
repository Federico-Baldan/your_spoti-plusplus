import { formatRate } from "@/lib/skips";
import { meterWidth } from "./skips-format";

/** Rate as text plus a thin bar. */
export function RateMeter({ rate, label }: { rate: number; label: string }) {
  const text = formatRate(rate);
  return (
    <span className="inline-flex items-center gap-2">
      <span
        className="hidden h-2.5 w-20 overflow-hidden rounded-[5px] bg-[color-mix(in_srgb,var(--bar)_22%,transparent)] sm:block"
        role="meter"
        aria-label={label}
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={Math.round(meterWidth(rate))}
        aria-valuetext={text}
      >
        <span
          className="bg-bar block h-full rounded-[5px]"
          style={{ width: `${meterWidth(rate)}%` }}
        />
      </span>
      <span className="tabular text-right sm:w-14">{text}</span>
    </span>
  );
}
