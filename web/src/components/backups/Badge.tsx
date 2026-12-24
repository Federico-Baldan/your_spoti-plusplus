import type { ReactNode } from "react";
import { cn } from "@/lib/utils";

/** Small status label (deleted, +3, −2 …): outline, icon and word. */
export function Badge({
  children,
  tone = "muted",
}: {
  children: ReactNode;
  tone?: "muted" | "bad" | "good";
}) {
  return (
    <span
      className={cn(
        "border-input text-meta inline-flex items-center gap-1 rounded-md border px-2 font-semibold whitespace-nowrap [&_svg]:size-3.5",
        tone === "bad" && "border-bad text-bad",
        tone === "good" && "border-good text-good",
      )}
    >
      {children}
    </span>
  );
}
