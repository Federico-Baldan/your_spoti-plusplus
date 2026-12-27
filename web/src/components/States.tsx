import type { ReactNode } from "react";
import { AlertCircle, Loader2, RotateCcw } from "lucide-react";
import { useTranslation } from "react-i18next";
import { ApiError } from "@/api/client";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import i18n from "@/i18n";
import { DateFormatter } from "@/lib/date";
import { cn } from "@/lib/utils";

export function Spinner({
  className,
  label,
}: {
  className?: string;
  label?: string;
}) {
  const { t } = useTranslation("components");
  return (
    <span
      role="status"
      className={cn(
        "text-meta text-muted-foreground inline-flex items-center gap-2",
        className,
      )}
    >
      <Loader2 className="size-4 animate-spin" aria-hidden />
      <span>{label ?? t("states.loading")}</span>
    </span>
  );
}

/** Skeleton rows in the shape of a ranked list, while a section loads. */
export function LoadingRows({
  rows = 5,
  label,
  className,
}: {
  rows?: number;
  label?: string;
  className?: string;
}) {
  const { t } = useTranslation("components");
  return (
    <div role="status" className={className}>
      <span className="sr-only">{label ?? t("states.loading")}</span>
      <div aria-hidden>
        {Array.from({ length: rows }, (_, i) => (
          <div
            key={i}
            className="flex min-h-14 items-center gap-3 border-t py-2"
          >
            <Skeleton className="rounded-art size-10 shrink-0" />
            <div className="grid min-w-0 flex-1 gap-1.5">
              <Skeleton className="h-3.5 w-2/5" />
              <Skeleton className="h-3 w-1/4" />
            </div>
            <Skeleton className="h-4 w-10" />
          </div>
        ))}
      </div>
    </div>
  );
}

/** Placeholder of a page that is still loading: a rule, a heading and rows. */
export function PageLoading({ label }: { label?: string }) {
  return (
    <div>
      <Skeleton className="mb-8 h-9 w-56" />
      <div className="border-rule border-t-2 pt-4">
        <LoadingRows rows={6} label={label} />
      </div>
    </div>
  );
}

export function EmptyState({
  title,
  children,
  icon,
  action,
  className,
}: {
  title: ReactNode;
  children?: ReactNode;
  icon?: ReactNode;
  action?: ReactNode;
  className?: string;
}) {
  return (
    <div className={cn("flex flex-col items-start gap-2 py-4", className)}>
      {icon && <div className="text-muted-foreground">{icon}</div>}
      <p className="text-base font-semibold">{title}</p>
      {children && (
        <div className="text-ui text-muted-foreground max-w-[60ch] leading-normal">
          {children}
        </div>
      )}
      {action && <div className="mt-2">{action}</div>}
    </div>
  );
}

/** Error text for an API error (in the UI language). */
export function errorText(err: unknown): string {
  if (err instanceof ApiError) {
    if (err.code === "SPOTIFY_LIMIT")
      return err.retryAfter
        ? i18n.t("common:spotifyErrors.limitUntil", {
            time: DateFormatter.dateTime(
              new Date(Date.now() + err.retryAfter * 1000),
            ),
          })
        : i18n.t("common:spotifyErrors.limit");
    if (err.code === "ANSWER_TOO_LARGE")
      return i18n.t("common:errors.tooLarge");
    if (err.status === 403) return i18n.t("common:errors.forbidden");
    if (err.status === 404) return i18n.t("common:errors.notFound");
    if (err.status >= 500)
      return i18n.t("common:errors.server", {
        detail: `${err.status}${err.code ? `, ${err.code}` : ""}`,
      });
    return (
      err.message ||
      err.code ||
      i18n.t("common:errors.status", { status: err.status })
    );
  }
  if (err instanceof TypeError) return i18n.t("common:errors.unreachable");
  return i18n.t("common:errors.unknown");
}

export function ErrorState({
  error,
  retry,
  className,
}: {
  error: unknown;
  retry?: () => void;
  className?: string;
}) {
  const { t } = useTranslation("components");
  return (
    <div
      role="alert"
      className={cn(
        "text-ui flex flex-wrap items-center gap-x-4 gap-y-2 py-3",
        className,
      )}
    >
      <p className="flex min-w-0 items-start gap-2">
        <AlertCircle className="text-bad mt-0.5 size-4 shrink-0" aria-hidden />
        <span className="min-w-0 break-words">
          {t("states.loadError", { error: errorText(error) })}
        </span>
      </p>
      {retry && (
        <Button type="button" variant="outline" size="sm" onClick={retry}>
          <RotateCcw className="size-4" aria-hidden />
          {t("common:actions.retry")}
        </Button>
      )}
    </div>
  );
}
