import type { ReactNode } from "react";
import { X, type LucideIcon } from "lucide-react";
import { cn } from "@/lib/utils";

/** Full width strip above the content: icon, what happened, what to do. */
export function Banner({
  icon: Icon,
  title,
  children,
  action,
  onDismiss,
  dismissLabel,
  role,
  label,
  className,
}: {
  icon: LucideIcon;
  title?: ReactNode;
  children: ReactNode;
  action?: ReactNode;
  onDismiss?: () => void;
  dismissLabel?: string;
  role?: "region" | "status";
  label?: string;
  className?: string;
}) {
  return (
    <div
      role={role}
      aria-label={label}
      className={cn("bg-card border-b", className)}
    >
      <div className="page-frame flex items-start gap-3 py-3">
        <Icon className="text-ring mt-0.5 size-5 shrink-0" aria-hidden />
        <div className="text-ui min-w-0 flex-1">
          {title && <p className="font-semibold">{title}</p>}
          <div className="text-muted-foreground max-w-[75ch]">{children}</div>
          {action && <div className="mt-2">{action}</div>}
        </div>
        {onDismiss && (
          <button
            type="button"
            onClick={onDismiss}
            aria-label={dismissLabel}
            className="hover:bg-accent -my-1 inline-flex size-11 shrink-0 cursor-pointer items-center justify-center rounded-md"
          >
            <X className="size-5" aria-hidden />
          </button>
        )}
      </div>
    </div>
  );
}
