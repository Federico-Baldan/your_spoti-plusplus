import { cn } from "@/lib/utils";

/** Look of one choice of a segmented control or chip row. */
export const toggleClass = (active: boolean) =>
  cn(
    "min-h-10 rounded-md border px-3 text-ui font-semibold transition-colors pointer-coarse:min-h-11 disabled:opacity-45",
    active
      ? "border-signal text-foreground shadow-[inset_0_0_0_1px_var(--signal)]"
      : "border-border text-muted-foreground hover:bg-accent hover:text-foreground",
  );
