import { useId, type ReactNode } from "react";
import { cn } from "@/lib/utils";

interface SectionProps {
  title?: ReactNode;
  description?: ReactNode;
  actions?: ReactNode;
  children?: ReactNode;
  className?: string;
  bodyClassName?: string;
  /** Prefix of the heading id (else generated). */
  id?: string;
}

/**
 * A part of a page: a 2px rule, the heading, the content. No card around it.
 * Side by side, put the sections in a `cols cols-2|cols-3|cols-wide` grid.
 */
export function Section({
  title,
  description,
  actions,
  children,
  className,
  bodyClassName,
  id,
}: SectionProps) {
  const generated = useId();
  const headingId = title ? `${id ?? generated}-title` : undefined;
  return (
    <section
      aria-labelledby={headingId}
      className={cn(
        "border-rule flex min-w-0 flex-col border-t-2 pt-4",
        className,
      )}
    >
      {(title || actions) && (
        <SectionHeader
          id={headingId}
          title={title}
          description={description}
          actions={actions}
        />
      )}
      <div className={cn("min-w-0 flex-1", bodyClassName)}>{children}</div>
    </section>
  );
}

export function SectionHeader({
  id,
  title,
  description,
  actions,
}: Pick<SectionProps, "id" | "title" | "description" | "actions">) {
  return (
    <header className="mb-3 flex flex-wrap items-start justify-between gap-x-4 gap-y-2">
      <div className="min-w-0">
        {title && (
          <h2 id={id} className="section-title text-section">
            {title}
          </h2>
        )}
        {description && (
          <p className="text-meta text-muted-foreground mt-1 max-w-[65ch]">
            {description}
          </p>
        )}
      </div>
      {actions && (
        <div className="flex flex-wrap items-center gap-2">{actions}</div>
      )}
    </header>
  );
}
