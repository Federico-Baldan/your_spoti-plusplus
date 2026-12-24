import { cn } from "@/lib/utils";
import { toggleClass } from "./toggle-class";

/** The look of a toggle in a row: outlined, the selected one in ink. */
/** Segmented control (radiogroup), two to four choices. */
export function Segmented<T extends string>({
  value,
  options,
  onChange,
  label,
  className,
}: {
  value: T;
  options: { value: T; label: string }[];
  onChange: (v: T) => void;
  label: string;
  className?: string;
}) {
  return (
    <div
      role="radiogroup"
      aria-label={label}
      className={cn("flex flex-wrap gap-1", className)}
    >
      {options.map((o) => (
        <button
          key={o.value}
          type="button"
          role="radio"
          aria-checked={o.value === value}
          onClick={() => onChange(o.value)}
          className={toggleClass(o.value === value)}
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}
