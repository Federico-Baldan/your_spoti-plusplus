import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { EmptyState, ErrorState, LoadingRows } from "../States";
import { InfiniteSentinel } from "../InfiniteSentinel";

interface Props {
  isLoading: boolean;
  error: unknown;
  retry: () => void;
  isEmpty: boolean;
  emptyTitle: string;
  hasMore: boolean;
  isFetchingMore: boolean;
  moreError: unknown;
  loadMore: () => void;
  children: ReactNode;
}

/** Loading, error and empty states and infinite loading for top lists. */
export function TopListShell({
  isLoading,
  error,
  retry,
  isEmpty,
  emptyTitle,
  hasMore,
  isFetchingMore,
  moreError,
  loadMore,
  children,
}: Props) {
  const { t } = useTranslation("stats");
  const ruled = "border-rule border-t-2 pt-4";
  return (
    <section aria-label={t("ranking")} className="min-w-0">
      {isLoading ? (
        <div className={ruled}>
          <LoadingRows rows={8} />
        </div>
      ) : error && isEmpty ? (
        <div className={ruled}>
          <ErrorState error={error} retry={retry} />
        </div>
      ) : isEmpty ? (
        <div className={ruled}>
          <EmptyState title={emptyTitle}>{t("topList.empty")}</EmptyState>
        </div>
      ) : (
        <>
          {children}
          <InfiniteSentinel
            onVisible={loadMore}
            loading={isFetchingMore}
            hasMore={hasMore}
            error={moreError}
          />
        </>
      )}
    </section>
  );
}
