import symbol from "@/assets/brand/symbol.svg";
import { cn } from "@/lib/utils";

/**
 * The lockup: the symbol and the name. The symbol is one file
 * (assets/brand/symbol.svg), the name is plain type in ink, nudged up so that
 * its lowercase letters are centred on the symbol.
 */
export function Logo({ className }: { className?: string }) {
  return (
    <span
      translate="no"
      className={cn(
        "inline-flex items-center gap-1.5 text-[1.3125rem] leading-none font-[850] tracking-[-0.02em] whitespace-nowrap",
        className,
      )}
    >
      <img src={symbol} alt="" width={28} height={28} className="size-7" />
      <span className="inline-block -translate-y-[0.12em]">your_spoti++</span>
    </span>
  );
}
