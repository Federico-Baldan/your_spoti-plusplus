import type { ReactNode } from "react";
import { useApp } from "@/context/app-context";
import { useDocumentTitle } from "@/hooks/use-document-title";
import { intervalToDisplay } from "@/lib/date";
import { cn } from "@/lib/utils";
import { IntervalSelector } from "./IntervalSelector";
import { StoryButton } from "./StoryButton";

interface Props {
  title: ReactNode;
  /** Plain text for document.title (when title is not a string). */
  documentTitle?: string;
  subtitle?: ReactNode;
  leading?: ReactNode;
  actions?: ReactNode;
  /** Shows the global interval selector (default true). */
  showInterval?: boolean;
  /** "Play listening story" beside the interval selector. */
  story?: boolean;
  className?: string;
}

export function PageHeader({
  title,
  documentTitle,
  subtitle,
  leading,
  actions,
  showInterval = true,
  story = false,
  className,
}: Props) {
  const { intervalDetail, setIntervalDetail, interval } = useApp();
  const docTitle =
    documentTitle ?? (typeof title === "string" ? title : undefined);
  useDocumentTitle(docTitle);

  return (
    <header className={cn("mb-6 md:mb-8", className)}>
      <div className="flex flex-wrap items-end justify-between gap-x-8 gap-y-4">
        <div className="flex min-w-0 items-center gap-4">
          {leading}
          <div className="min-w-0">
            <h1 className="headline text-title">{title}</h1>
            {subtitle && (
              <div className="text-ui text-muted-foreground mt-1 max-w-[60ch]">
                {subtitle}
              </div>
            )}
            {showInterval && (
              <p className="text-meta text-muted-foreground tabular mt-1">
                {intervalToDisplay(interval.start, interval.end)}
              </p>
            )}
          </div>
        </div>
        {actions && (
          <div className="flex max-w-full flex-wrap items-center gap-2">
            {actions}
          </div>
        )}
      </div>
      {showInterval && (
        <div className="mt-4 flex flex-wrap items-center justify-between gap-3 md:mt-6">
          <IntervalSelector
            value={intervalDetail}
            onChange={setIntervalDetail}
          />
          {story && <StoryButton />}
        </div>
      )}
    </header>
  );
}
