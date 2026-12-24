import { keepPreviousData, useInfiniteQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { Info, Loader2 } from "lucide-react";
import { api } from "@/api/endpoints";
import { Section } from "@/components/Section";
import { PageHeader } from "@/components/PageHeader";
import {
  EstimatedTable,
  HistoryTable,
  MeasuredTable,
} from "@/components/skips/SkipTables";
import { SKIPS_PAGE } from "@/components/skips/skips-format";
import { Kpi, KpiRow } from "@/components/Kpi";
import { EmptyState, ErrorState, LoadingRows } from "@/components/States";
import { Button } from "@/components/ui/button";
import { useApp } from "@/context/app-context";
import { spotifyLoginUrl } from "@/lib/auth";
import { DateFormatter } from "@/lib/date";
import { formatNumber } from "@/lib/format";
import { intervalKey } from "@/lib/intervals";
import {
  coversIntervalPartially,
  formatRate,
  measuredState,
  overallRate,
  trackedSinceLabel,
} from "@/lib/skips";
import { cn } from "@/lib/utils";

const PLAYBACK_SCOPE = "user-read-playback-state";

function MoreButton({
  onClick,
  loading,
}: {
  onClick: () => void;
  loading: boolean;
}) {
  const { t } = useTranslation("skips");
  return (
    <div className="mt-4">
      <Button variant="outline" onClick={onClick} disabled={loading}>
        {loading && (
          <Loader2 className="mr-2 size-4 animate-spin" aria-hidden />
        )}
        {t("loadMore")}
      </Button>
    </div>
  );
}

export default function Skips() {
  const { t } = useTranslation("skips");
  const { user, guest, interval } = useApp();
  // Both lists come in one response and share nb/offset; the server allows nb ≤ 100,
  // so more rows are loaded as further pages (offset) and appended per list.
  const q = useInfiniteQuery({
    queryKey: ["skips", intervalKey(interval)],
    queryFn: ({ pageParam }) =>
      api.skips(interval.start, interval.end, SKIPS_PAGE, pageParam),
    initialPageParam: 0,
    getNextPageParam: (last, pages) =>
      last.songs.length >= SKIPS_PAGE ||
      last.estimated.length >= SKIPS_PAGE ||
      (last.history?.length ?? 0) >= SKIPS_PAGE
        ? pages.length * SKIPS_PAGE
        : undefined,
    placeholderData: keepPreviousData,
  });
  const pages = q.data?.pages ?? [];
  const first = pages[0];
  const lastPage = pages[pages.length - 1];
  const data = first && {
    ...first,
    songs: pages.flatMap((p) => p.songs),
    estimated: pages.flatMap((p) => p.estimated),
    history: pages.flatMap((p) => p.history ?? []),
  };
  const moreSongs = !!lastPage && lastPage.songs.length >= SKIPS_PAGE;
  const moreEstimated = !!lastPage && lastPage.estimated.length >= SKIPS_PAGE;
  const moreHistory =
    !!lastPage && (lastPage.history?.length ?? 0) >= SKIPS_PAGE;
  const historyRange = data?.historyRange ?? null;
  const historyTotals = data?.historyTotals ?? null;
  const loadMore = () => void q.fetchNextPage();
  const loadingMore = q.isFetchingNextPage;
  const stale = q.isPlaceholderData;

  const trackingEnabled = user?.settings.skipTracking !== false;
  const missingScope = (user?.missingScopes ?? []).includes(PLAYBACK_SCOPE);
  const state = data ? measuredState(data, trackingEnabled) : null;
  const since = data ? trackedSinceLabel(data.trackedSince) : null;
  const partial = data
    ? coversIntervalPartially(data.trackedSince, interval.start)
    : false;

  return (
    <>
      <PageHeader title={t("title")} subtitle={t("subtitle")} />

      {q.error && !data && (
        <ErrorState error={q.error} retry={() => void q.refetch()} />
      )}
      {/* one request feeds all lists: the failure is told once, on top */}
      {q.isFetchNextPageError && (
        <ErrorState error={q.error} retry={loadMore} />
      )}

      <div
        className={cn("grid gap-12 transition-opacity", stale && "opacity-60")}
      >
        {/* Measured */}
        <div className="grid gap-8">
          {(q.isLoading || state === "data") && (
            <KpiRow count={3}>
              <Kpi
                label={t("measured.events")}
                loading={q.isLoading}
                value={data && formatNumber(data.totals.events)}
              />
              <Kpi
                label={t("measured.skipped")}
                loading={q.isLoading}
                value={data && formatNumber(data.totals.skips)}
              />
              <Kpi
                label={t("measured.rate")}
                loading={q.isLoading}
                value={data && formatRate(overallRate(data.totals))}
              />
            </KpiRow>
          )}

          {state === "data" && partial && data?.trackedSince && (
            <p className="text-ui flex items-start gap-2">
              <Info className="text-ring mt-0.5 size-4 shrink-0" aria-hidden />
              {t("measured.partial", {
                date: DateFormatter.longDate(new Date(data.trackedSince)),
              })}
            </p>
          )}

          <Section
            title={t("measured.heading")}
            description={
              <>
                {since && <>{t("measured.since", { since })}. </>}
                {state === "data" && t("measured.panelDescription")}
              </>
            }
          >
            {q.isLoading && <LoadingRows rows={6} />}

            {state === "disabled" && (
              <EmptyState
                title={t("disabled.title")}
                action={
                  !guest && (
                    <Button asChild variant="outline">
                      <Link to="/settings/statistics">
                        {t("disabled.toSettings")}
                      </Link>
                    </Button>
                  )
                }
              >
                {t("disabled.text")}
              </EmptyState>
            )}

            {state === "waiting" && (
              <EmptyState
                title={t("waiting.title")}
                action={
                  !guest &&
                  missingScope && (
                    <Button
                      onClick={() =>
                        window.location.assign(spotifyLoginUrl("/skips"))
                      }
                    >
                      {t("waiting.reconnect")}
                    </Button>
                  )
                }
              >
                {t("waiting.text", { scope: PLAYBACK_SCOPE })}
                {missingScope && ` ${t("waiting.missingScope")}`}
              </EmptyState>
            )}

            {state === "empty" && (
              <EmptyState title={t("empty.title")}>
                {t("empty.text")}
              </EmptyState>
            )}

            {state === "data" && data && (
              <>
                {data.songs.length > 0 ? (
                  <MeasuredTable songs={data.songs} />
                ) : (
                  <EmptyState title={t("noSkips.title")}>
                    {t("noSkips.text")}
                  </EmptyState>
                )}
                {moreSongs && (
                  <MoreButton onClick={loadMore} loading={loadingMore} />
                )}
              </>
            )}
          </Section>
        </div>

        {/* From the Spotify data export */}
        {(historyRange || data) && (
          <div className="grid gap-8">
            {historyRange && historyTotals && (
              <KpiRow count={3}>
                <Kpi
                  label={t("history.entries")}
                  value={formatNumber(historyTotals.entries)}
                  note={t("history.ofWhichSkipped", {
                    n: formatNumber(historyTotals.skips),
                  })}
                />
                <Kpi
                  label={t("history.chosen")}
                  value={formatNumber(historyTotals.chosen)}
                  note={t("history.ofWhichSkipped", {
                    n: formatNumber(historyTotals.chosenSkips),
                  })}
                />
                <Kpi
                  label={t("history.passive")}
                  value={formatNumber(historyTotals.passive)}
                  note={t("history.ofWhichSkipped", {
                    n: formatNumber(historyTotals.passiveSkips),
                  })}
                />
              </KpiRow>
            )}

            <Section
              title={t("history.heading")}
              description={
                historyRange ? (
                  <>
                    {t("history.range", {
                      first: DateFormatter.longDate(
                        new Date(historyRange.first),
                      ),
                      last: DateFormatter.longDate(new Date(historyRange.last)),
                    })}
                    . {t("history.panelDescription")}
                  </>
                ) : undefined
              }
            >
              {!historyRange ? (
                <EmptyState title={t("history.noImport.title")}>
                  {t("history.noImport.text")}
                </EmptyState>
              ) : data && data.history.length === 0 ? (
                <EmptyState title={t("history.noSkips.title")}>
                  {t("history.noSkips.text")}
                </EmptyState>
              ) : (
                data && (
                  <>
                    <HistoryTable items={data.history} />
                    {moreHistory && (
                      <MoreButton onClick={loadMore} loading={loadingMore} />
                    )}
                  </>
                )
              )}
            </Section>
          </div>
        )}

        {/* Estimated from gaps in the history */}
        <Section
          title={t("estimated.heading")}
          description={t("estimated.panelDescription")}
        >
          {q.isLoading && <LoadingRows rows={6} />}
          {data && data.estimated.length === 0 && (
            <EmptyState title={t("estimated.empty.title")}>
              {t("estimated.empty.text")}
            </EmptyState>
          )}
          {data && data.estimated.length > 0 && (
            <>
              <EstimatedTable items={data.estimated} />
              {moreEstimated && (
                <MoreButton onClick={loadMore} loading={loadingMore} />
              )}
            </>
          )}
        </Section>
      </div>
    </>
  );
}
